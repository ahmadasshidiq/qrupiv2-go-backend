package billing_public

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"os"
	"strings"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"
	"clasenna-go-backend/libs/models"
	"clasenna-go-backend/libs/stores"
	"clasenna-go-backend/src/users"

	"gorm.io/gorm"
)

var (
	errNotFound   = errors.New("checkout not found")
	errEmailInUse = errors.New("email sudah terdaftar, silakan masuk ke dashboard Qrupi untuk melanjutkan pembayaran")
	errNameInUse  = errors.New("nama institusi sudah terdaftar, hubungi tim Qrupi bila ini sekolah Anda")
)

type Service struct {
	DB     *gorm.DB
	JaxPay *jaxpay.Client
}

func NewService(db *gorm.DB, client *jaxpay.Client) *Service { return &Service{DB: db, JaxPay: client} }

type CheckoutResult struct {
	Token   string                 `json:"token,omitempty"`
	Invoice *models.Invoice        `json:"invoice"`
	Payment *models.InvoicePayment `json:"payment"`
}

// checkout registers the school (inactive until paid), its admin account, a
// pending subscription with its first invoice, then starts the payment.
func (s *Service) checkout(ctx context.Context, d CheckoutDTO, logo multipart.File, logoHeader *multipart.FileHeader) (*CheckoutResult, error) {
	token := billing.NewToken()
	var inv *models.Invoice
	var logoURL string
	bucket := os.Getenv("MINIO_PRODUCT_BUCKET")
	e := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		plan, e := billing.ActivePlan(tx, d.PlanID)
		if e != nil {
			return e
		}
		var n int64
		if tx.Model(&models.User{}).Where("email = ?", d.Email).Count(&n); n > 0 {
			return errEmailInUse
		}
		if tx.Model(&models.Institution{}).Where("lower(name) = lower(?)", d.InstitutionName).Count(&n); n > 0 {
			return errNameInUse
		}
		inst := models.Institution{
			Name: d.InstitutionName, Code: helpers.GenerateInstitutionCode(d.InstitutionName),
			Phone: d.Phone, Status: models.InstitutionStatusInactive,
		}
		if e := tx.Create(&inst).Error; e != nil {
			return e
		}
		if logo != nil {
			url, e := stores.UploadToMinio(logo, bucket, inst.ID.String(), logoHeader.Filename, logoHeader.Header.Get("Content-Type"), logoHeader.Size)
			if e != nil {
				return fmt.Errorf("gagal mengunggah logo: %w", e)
			}
			logoURL = url
			if e := tx.Model(&inst).Update("avatar_url", url).Error; e != nil {
				return e
			}
		}
		us := users.UserService{DB: tx}
		if _, e := us.CreateUser(nil, users.CreateDTO{
			Name: d.Name, Email: d.Email, Password: d.Password, Type: "admin", RoleID: os.Getenv("SEED_ROLE_ID_ADMIN"),
			InstitutionID: inst.ID.String(), ContextType: "-", ContextCode: "-", Status: "active",
		}); e != nil {
			return fmt.Errorf("gagal membuat akun admin: %w", e)
		}
		if inv, e = billing.CreateNewInvoice(tx, inst.ID, plan, d.StudentCount, "Pendaftaran melalui website"); e != nil {
			return e
		}
		inv.CheckoutToken = token
		return tx.Model(inv).Update("checkout_token", token).Error
	})
	if e != nil {
		if logoURL != "" {
			stores.DeleteMinioFiles(bucket, logoURL)
		}
		return nil, e
	}
	res := &CheckoutResult{Token: token, Invoice: inv}
	if d.Method == "" {
		return res, nil
	}
	// The school is registered even if the gateway call fails; the buyer can
	// retry with /checkout/:id/pay or pay later from the CRM.
	res.Payment, e = s.startPayment(ctx, inv, PayDTO{Method: d.Method, BankCode: d.BankCode, ProductCode: d.ProductCode}, d.Name, d.Email, d.Phone)
	return res, e
}

func (s *Service) findByToken(id, token string) (*models.Invoice, error) {
	var inv models.Invoice
	if e := s.DB.First(&inv, "id = ?", id).Error; e != nil {
		return nil, errNotFound
	}
	if inv.CheckoutToken == "" || subtle.ConstantTimeCompare([]byte(inv.CheckoutToken), []byte(token)) != 1 {
		return nil, errNotFound
	}
	return &inv, nil
}

func (s *Service) status(ctx context.Context, id, token string) (*CheckoutResult, error) {
	inv, e := s.findByToken(id, token)
	if e != nil {
		return nil, e
	}
	var p models.InvoicePayment
	if e := s.DB.Where("invoice_id = ?", inv.ID).Order("created_at desc").First(&p).Error; e == nil {
		if e := billing.SyncGatewayPayment(ctx, s.DB, s.JaxPay, &p); e != nil {
			slog.WarnContext(ctx, "jaxpay sync failed", "payment_id", p.ID, "error", e)
		}
		if p.Status == models.PaymentStatusPaid {
			s.DB.First(inv, "id = ?", inv.ID)
		}
		return &CheckoutResult{Invoice: inv, Payment: &p}, nil
	}
	return &CheckoutResult{Invoice: inv}, nil
}

func (s *Service) pay(ctx context.Context, id, token string, d PayDTO) (*CheckoutResult, error) {
	inv, e := s.findByToken(id, token)
	if e != nil {
		return nil, e
	}
	var admin models.User
	s.DB.Where("institution_id = ? AND type = ?", inv.InstitutionID, "admin").Order("created_at asc").First(&admin)
	var inst models.Institution
	s.DB.Select("phone").First(&inst, "id = ?", inv.InstitutionID)
	p, e := s.startPayment(ctx, inv, d, admin.Name, admin.Email, inst.Phone)
	return &CheckoutResult{Invoice: inv, Payment: p}, e
}

func (s *Service) startPayment(ctx context.Context, inv *models.Invoice, d PayDTO, name, email, phone string) (*models.InvoicePayment, error) {
	returnURL := ""
	if d.Method == "direct_debit" {
		returnURL = fmt.Sprintf("%s?invoice=%s&token=%s", helpers.ConfigString("BILLING_CP_RETURN_URL", "http://localhost:3000/checkout/status"), inv.ID, inv.CheckoutToken)
	}
	var inst models.Institution
	s.DB.Select("name").First(&inst, "id = ?", inv.InstitutionID)
	return billing.StartGatewayPayment(ctx, s.DB, s.JaxPay, inv, billing.GatewayRequest{
		Method: d.Method, BankCode: d.BankCode, ProductCode: d.ProductCode, ReturnURL: returnURL,
		CustomerName: strings.TrimSpace(inst.Name), CustomerEmail: email, CustomerPhone: phone,
	})
}

// webhook handles X-JaxPay-* signed events. Unknown references are
// acknowledged so JaxPay stops retrying events that are not ours.
func (s *Service) webhook(ctx context.Context, ts, sig string, body []byte) error {
	if e := s.JaxPay.VerifyWebhook(ts, sig, body); e != nil {
		return e
	}
	var ev jaxpay.WebhookEvent
	if e := json.Unmarshal(body, &ev); e != nil {
		return e
	}
	var p models.InvoicePayment
	e := s.DB.Where("reference_id = ? OR (jaxpay_payment_id = ? AND jaxpay_payment_id <> '')", ev.Data.ReferenceID, ev.Data.ID).First(&p).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		slog.WarnContext(ctx, "jaxpay webhook for unknown payment", "reference_id", ev.Data.ReferenceID)
		return nil
	}
	if e != nil {
		return e
	}
	status := models.PaymentStatus(ev.Data.Status)
	if status == models.PaymentStatusPending {
		return nil
	}
	if status == models.PaymentStatusPaid && ev.Data.Amount != p.Amount {
		slog.ErrorContext(ctx, "jaxpay webhook amount mismatch", "payment_id", p.ID, "expected", p.Amount, "got", ev.Data.Amount)
		return nil
	}
	return billing.ApplyPaymentStatus(s.DB, &p, status, ev.Data.PaidAt)
}
