package billing

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"
	"clasenna-go-backend/libs/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrInvoiceNotPayable = errors.New("tagihan tidak dapat dibayar")

type GatewayRequest struct {
	Method        string
	BankCode      string
	ProductCode   string
	ReturnURL     string
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
}

// StartGatewayPayment reuses a still-valid pending payment for the same
// method/bank/product, otherwise creates a new JaxPay transaction.
func StartGatewayPayment(ctx context.Context, db *gorm.DB, client *jaxpay.Client, inv *models.Invoice, r GatewayRequest) (*models.InvoicePayment, error) {
	if inv.Status != models.InvoiceStatusUnpaid || inv.Amount <= 0 {
		return nil, ErrInvoiceNotPayable
	}
	var existing models.InvoicePayment
	e := db.Where("invoice_id = ? AND channel = ? AND status = ? AND method = ? AND bank_code = ? AND product_code = ? AND amount = ? AND (expired_at IS NULL OR expired_at > ?)",
		inv.ID, models.PaymentChannelGateway, models.PaymentStatusPending, r.Method, r.BankCode, r.ProductCode, inv.Amount, time.Now().Add(time.Minute)).
		Order("created_at desc").First(&existing).Error
	if e == nil {
		return &existing, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}

	p := &models.InvoicePayment{
		ID: uuid.New(), InvoiceID: inv.ID, InstitutionID: inv.InstitutionID, Channel: models.PaymentChannelGateway,
		Method: r.Method, BankCode: r.BankCode, ProductCode: r.ProductCode, Amount: inv.Amount, Status: models.PaymentStatusPending,
	}
	p.ReferenceID = "QRUPI-" + p.ID.String()
	res, e := client.CreatePayment(ctx, jaxpay.CreatePaymentRequest{
		ReferenceID: p.ReferenceID, Method: r.Method, Amount: inv.Amount,
		CustomerName: r.CustomerName, CustomerEmail: r.CustomerEmail, CustomerPhone: r.CustomerPhone,
		BankCode: r.BankCode, ProductCode: r.ProductCode, ReturnURL: r.ReturnURL,
		Description:    "Langganan Qrupi " + inv.Number,
		ExpiredMinutes: helpers.ConfigInt("BILLING_PAYMENT_EXPIRED_MINUTES", 1440),
		Metadata:       map[string]any{"invoice_id": inv.ID, "invoice_number": inv.Number, "institution_id": inv.InstitutionID},
	})
	if e != nil {
		return nil, e
	}
	applyGatewayFields(p, res)
	if e := db.Create(p).Error; e != nil {
		return nil, e
	}
	if p.Status != models.PaymentStatusPending {
		return p, ApplyPaymentStatus(db, p, p.Status, p.PaidAt)
	}
	return p, nil
}

func applyGatewayFields(p *models.InvoicePayment, res *jaxpay.Payment) {
	p.JaxpayPaymentID = res.ID
	p.Status = models.PaymentStatus(res.Status)
	p.ExpiredAt, p.PaidAt = res.ExpiredAt, res.PaidAt
	p.VANumber, p.QRString, p.QRURL, p.RedirectURL = deref(res.VANumber), deref(res.QRString), deref(res.QRURL), deref(res.RedirectURL)
	if raw, e := json.Marshal(res); e == nil {
		p.Raw = raw
	}
}

// SyncGatewayPayment pulls the latest status from JaxPay (fallback when a
// webhook is late).
func SyncGatewayPayment(ctx context.Context, db *gorm.DB, client *jaxpay.Client, p *models.InvoicePayment) error {
	if p.Channel != models.PaymentChannelGateway || p.Status != models.PaymentStatusPending || p.JaxpayPaymentID == "" {
		return nil
	}
	res, e := client.GetPayment(ctx, p.JaxpayPaymentID)
	if e != nil {
		return e
	}
	if models.PaymentStatus(res.Status) == models.PaymentStatusPending {
		return nil
	}
	return ApplyPaymentStatus(db, p, models.PaymentStatus(res.Status), res.PaidAt)
}

// ApplyPaymentStatus moves a pending payment to its final status and, when
// paid, fulfils the invoice in the same transaction. Idempotent.
func ApplyPaymentStatus(db *gorm.DB, p *models.InvoicePayment, status models.PaymentStatus, paidAt *time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{"status": status}
		if paidAt != nil {
			updates["paid_at"] = *paidAt
		}
		r := tx.Model(&models.InvoicePayment{}).Where("id = ? AND status = ?", p.ID, models.PaymentStatusPending).Updates(updates)
		if r.Error != nil {
			return r.Error
		}
		p.Status = status
		if paidAt != nil {
			p.PaidAt = paidAt
		}
		if r.RowsAffected == 0 || status != models.PaymentStatusPaid {
			return nil
		}
		var inv models.Invoice
		if e := tx.First(&inv, "id = ?", p.InvoiceID).Error; e != nil {
			return e
		}
		at := time.Now()
		if paidAt != nil {
			at = *paidAt
		}
		if e := MarkInvoicePaid(tx, &inv, at); e != nil && !errors.Is(e, ErrInvoiceSettled) {
			return e
		}
		return nil
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
