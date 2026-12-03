package invoice_payments

import (
	"errors"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"
	"clasenna-go-backend/libs/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Service struct {
	DB     *gorm.DB
	JaxPay *jaxpay.Client
}

func NewService(db *gorm.DB, client *jaxpay.Client) *Service { return &Service{DB: db, JaxPay: client} }

const baseQuery = `select p.id, p.invoice_id, p.institution_id, p.channel, p.method, p.bank_code, p.product_code, p.amount,
	p.status, p.reference_id, p.va_number, p.expired_at, p.paid_at, p.proof_url, p.notes, p.created_at, p.updated_at,
	inv.number as invoice_number, inv.type as invoice_type, i.name as institution_name
	from invoice_payments p
	join invoices inv on inv.id = p.invoice_id
	join institutions i on i.id = p.institution_id`

func (s *Service) getAll(x *gin.Context, d DefaultFindDTO) (*helpers.PaginatedResult, error) {
	params := map[string]interface{}{}
	for k, v := range x.Request.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	if id := x.GetString("institution_id"); id != "" {
		params["p.institution_id"] = id
	}
	sortBy := d.SortBy
	if sortBy == "" {
		sortBy = "created_at"
	}
	return helpers.BuildPaginatedQuery(x, s.DB, params, "invoice_payments", baseQuery, "", "", sortBy)
}

func (s *Service) getByID(x *gin.Context, id string) (*models.InvoicePayment, error) {
	q := s.DB.Where("id = ?", id)
	if inst := x.GetString("institution_id"); inst != "" {
		q = q.Where("institution_id = ?", inst)
	}
	var v models.InvoicePayment
	e := q.First(&v).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, e
}

func (s *Service) sync(x *gin.Context, id string) (*models.InvoicePayment, error) {
	v, e := s.getByID(x, id)
	if e != nil || v == nil {
		return v, e
	}
	return v, billing.SyncGatewayPayment(x.Request.Context(), s.DB, s.JaxPay, v)
}
