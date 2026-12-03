package invoices

import (
	"errors"
	"fmt"
	"mime/multipart"
	"os"
	"strings"
	"time"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"
	"clasenna-go-backend/libs/models"
	"clasenna-go-backend/libs/stores"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	errNotFound       = errors.New("invoice not found")
	errStaffOnly      = errors.New("hanya admin Qrupi yang dapat melakukan aksi ini")
	errNoInstitution  = errors.New("akun tidak terhubung ke institusi")
	errAmountTooSmall = errors.New("nominal pembayaran kurang dari total tagihan")
)

type Service struct {
	DB     *gorm.DB
	JaxPay *jaxpay.Client
}

func NewService(db *gorm.DB, client *jaxpay.Client) *Service { return &Service{DB: db, JaxPay: client} }

const baseQuery = `select inv.*, i.name as institution_name from invoices inv join institutions i on i.id = inv.institution_id`

func (s *Service) getAll(x *gin.Context, d DefaultFindDTO) (*helpers.PaginatedResult, error) {
	params := map[string]interface{}{}
	for k, v := range x.Request.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	params["inv.deleted_at.isnull"] = ""
	if id := x.GetString("institution_id"); id != "" {
		params["inv.institution_id"] = id
	}
	sortBy := d.SortBy
	if sortBy == "" {
		sortBy = "created_at"
	}
	return helpers.BuildPaginatedQuery(x, s.DB, params, "invoices", baseQuery, "", "", sortBy)
}

// find loads an invoice the caller is allowed to see.
func (s *Service) find(x *gin.Context, id string) (*models.Invoice, error) {
	q := s.DB.Where("id = ?", id)
	if inst := x.GetString("institution_id"); inst != "" {
		q = q.Where("institution_id = ?", inst)
	}
	var v models.Invoice
	if e := q.First(&v).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, errNotFound
		}
		return nil, e
	}
	return &v, nil
}

func (s *Service) getByID(x *gin.Context, id string) (map[string]interface{}, error) {
	inv, e := s.find(x, id)
	if e != nil {
		return nil, e
	}
	var payments []models.InvoicePayment
	if e := s.DB.Where("invoice_id = ?", inv.ID).Order("created_at desc").Find(&payments).Error; e != nil {
		return nil, e
	}
	var inst models.Institution
	s.DB.Select("id", "name", "code").First(&inst, "id = ?", inv.InstitutionID)
	return map[string]interface{}{"invoice": inv, "payments": payments, "institution": inst}, nil
}

func (s *Service) create(x *gin.Context, d CreateDTO) (*models.Invoice, error) {
	if x.GetString("institution_id") != "" {
		return nil, errStaffOnly
	}
	instID := uuid.MustParse(d.InstitutionID)
	var inv *models.Invoice
	e := s.DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if e := tx.Model(&models.Institution{}).Where("id = ?", instID).Count(&count).Error; e != nil || count == 0 {
			return errors.New("institusi tidak ditemukan")
		}
		plan, e := billing.ActivePlan(tx, d.PlanID)
		if e != nil {
			return e
		}
		switch d.Type {
		case "new":
			inv, e = billing.CreateNewInvoice(tx, instID, plan, d.StudentCount, d.Notes)
		case "renewal":
			pid := plan.ID
			inv, e = billing.RenewalInvoice(tx, d.InstitutionID, &pid)
		case "addon":
			inv, e = billing.CreateAddOnInvoice(tx, d.InstitutionID, d.StudentCount, d.Notes)
		}
		return e
	})
	return inv, e
}

func (s *Service) renewal(x *gin.Context, d RenewalDTO) (*models.Invoice, error) {
	inst := x.GetString("institution_id")
	if inst == "" {
		return nil, errNoInstitution
	}
	var planID *uuid.UUID
	if d.PlanID != nil {
		id := uuid.MustParse(*d.PlanID)
		planID = &id
	}
	var inv *models.Invoice
	e := s.DB.Transaction(func(tx *gorm.DB) (e error) {
		inv, e = billing.RenewalInvoice(tx, inst, planID)
		return e
	})
	return inv, e
}

func (s *Service) addOn(x *gin.Context, d AddOnDTO) (*models.Invoice, error) {
	inst := x.GetString("institution_id")
	if inst == "" {
		return nil, errNoInstitution
	}
	return billing.CreateAddOnInvoice(s.DB, inst, d.StudentCount, d.Notes)
}

func (s *Service) pay(x *gin.Context, id string, d PayDTO) (*models.InvoicePayment, error) {
	inv, e := s.find(x, id)
	if e != nil {
		return nil, e
	}
	var inst models.Institution
	if e := s.DB.First(&inst, "id = ?", inv.InstitutionID).Error; e != nil {
		return nil, e
	}
	var user models.User
	s.DB.Select("email").First(&user, "id = ?", x.GetString("user_id"))
	returnURL := ""
	if d.Method == "direct_debit" {
		returnURL = strings.TrimRight(helpers.ConfigString("BILLING_CRM_RETURN_URL", "http://localhost:5173/invoices"), "/") + "/" + inv.ID.String() + "/view"
	}
	return billing.StartGatewayPayment(x.Request.Context(), s.DB, s.JaxPay, inv, billing.GatewayRequest{
		Method: d.Method, BankCode: d.BankCode, ProductCode: d.ProductCode, ReturnURL: returnURL,
		CustomerName: inst.Name, CustomerEmail: user.Email, CustomerPhone: DigitsOnly(inst.Phone),
	})
}

func (s *Service) manualPayment(x *gin.Context, id string, d ManualPaymentDTO, file multipart.File, header *multipart.FileHeader) (*models.InvoicePayment, error) {
	if x.GetString("institution_id") != "" {
		return nil, errStaffOnly
	}
	inv, e := s.find(x, id)
	if e != nil {
		return nil, e
	}
	if inv.Status != models.InvoiceStatusUnpaid && inv.Status != models.InvoiceStatusExpired {
		return nil, billing.ErrInvoiceNotPayable
	}
	if d.Amount < inv.Amount {
		return nil, errAmountTooSmall
	}
	paidAt, e := time.Parse(time.RFC3339, d.PaidAt)
	if e != nil {
		return nil, errors.New("paid_at must be RFC3339")
	}
	method := d.Method
	if method == "" {
		method = "bank_transfer"
	}
	p := &models.InvoicePayment{
		ID: uuid.New(), InvoiceID: inv.ID, InstitutionID: inv.InstitutionID, Channel: models.PaymentChannelManual,
		Method: method, Amount: d.Amount, Status: models.PaymentStatusPaid, PaidAt: &paidAt, Notes: d.Notes,
	}
	p.ReferenceID = "MANUAL-" + p.ID.String()
	if uid, e := uuid.Parse(x.GetString("user_id")); e == nil {
		p.RecordedBy = &uid
	}
	if file != nil {
		url, e := stores.UploadToMinio(file, os.Getenv("MINIO_PRODUCT_BUCKET"), "payment-proofs/"+inv.InstitutionID.String(),
			header.Filename, header.Header.Get("Content-Type"), header.Size)
		if e != nil {
			return nil, fmt.Errorf("failed to upload proof: %w", e)
		}
		p.ProofURL = url
	}
	e = s.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(p).Error; e != nil {
			return e
		}
		return billing.MarkInvoicePaid(tx, inv, paidAt) // expired invoices can still be settled manually
	})
	if e != nil && p.ProofURL != "" {
		stores.DeleteMinioFiles(os.Getenv("MINIO_PRODUCT_BUCKET"), p.ProofURL)
	}
	return p, e
}

func (s *Service) cancel(x *gin.Context, id string) (*models.Invoice, error) {
	inv, e := s.find(x, id)
	if e != nil {
		return nil, e
	}
	if inv.Status != models.InvoiceStatusUnpaid {
		return nil, errors.New("hanya tagihan yang belum dibayar yang dapat dibatalkan")
	}
	if inv.Type == models.InvoiceTypeNew && x.GetString("institution_id") != "" {
		return nil, errStaffOnly
	}
	e = s.DB.Model(inv).Update("status", models.InvoiceStatusCancelled).Error
	return inv, e
}

// DigitsOnly keeps a phone number acceptable for JaxPay (numeric, max 17).
func DigitsOnly(v string) string {
	var b strings.Builder
	for _, r := range v {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() > 17 {
		return ""
	}
	return b.String()
}
