package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SubscriptionPlan is a sellable bundle. Price is per student for the whole
// bundle duration (e.g. Rp X per student for 6 months).
type SubscriptionPlan struct {
	ID              uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Name            string         `gorm:"type:varchar(255);not null" json:"name"`
	Description     string         `gorm:"type:text" json:"description"`
	DurationMonths  int            `gorm:"not null" json:"duration_months"`
	PricePerStudent int64          `gorm:"not null" json:"price_per_student"`
	MinStudents     int            `gorm:"not null;default:1" json:"min_students"`
	IsActive        bool           `gorm:"not null;default:true;index" json:"is_active"`
	CreatedAt       time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

type SubscriptionStatus string

const (
	SubscriptionStatusPending   SubscriptionStatus = "pending"
	SubscriptionStatusActive    SubscriptionStatus = "active"
	SubscriptionStatusExpired   SubscriptionStatus = "expired"
	SubscriptionStatusCancelled SubscriptionStatus = "cancelled"
)

type Subscription struct {
	ID              uuid.UUID          `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	InstitutionID   uuid.UUID          `gorm:"type:uuid;not null;index" json:"institution_id"`
	PlanID          uuid.UUID          `gorm:"type:uuid;not null;index" json:"plan_id"`
	PlanName        string             `gorm:"type:varchar(255)" json:"plan_name"`
	DurationMonths  int                `gorm:"not null" json:"duration_months"`
	PricePerStudent int64              `gorm:"not null" json:"price_per_student"`
	StudentQuota    int                `gorm:"not null" json:"student_quota"`
	StartAt         *time.Time         `json:"start_at"`
	EndAt           *time.Time         `gorm:"index" json:"end_at"`
	Status          SubscriptionStatus `gorm:"type:varchar(20);not null;index" json:"status"`
	CreatedAt       time.Time          `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time          `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt       gorm.DeletedAt     `gorm:"index" json:"-"`
}

type InvoiceType string

const (
	InvoiceTypeNew     InvoiceType = "new"
	InvoiceTypeRenewal InvoiceType = "renewal"
	InvoiceTypeAddOn   InvoiceType = "addon"
)

type InvoiceStatus string

const (
	InvoiceStatusUnpaid    InvoiceStatus = "unpaid"
	InvoiceStatusPaid      InvoiceStatus = "paid"
	InvoiceStatusExpired   InvoiceStatus = "expired"
	InvoiceStatusCancelled InvoiceStatus = "cancelled"
)

type Invoice struct {
	ID              uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Number          string         `gorm:"type:varchar(50);uniqueIndex;not null" json:"number"`
	InstitutionID   uuid.UUID      `gorm:"type:uuid;not null;index" json:"institution_id"`
	SubscriptionID  *uuid.UUID     `gorm:"type:uuid;index" json:"subscription_id"`
	PlanID          uuid.UUID      `gorm:"type:uuid;not null" json:"plan_id"`
	PlanName        string         `gorm:"type:varchar(255)" json:"plan_name"`
	Type            InvoiceType    `gorm:"type:varchar(20);not null;index" json:"type"`
	StudentCount    int            `gorm:"not null" json:"student_count"`
	DurationMonths  int            `gorm:"not null" json:"duration_months"`
	PricePerStudent int64          `gorm:"not null" json:"price_per_student"`
	Amount          int64          `gorm:"not null" json:"amount"`
	PeriodStart     *time.Time     `json:"period_start"`
	PeriodEnd       *time.Time     `json:"period_end"`
	Status          InvoiceStatus  `gorm:"type:varchar(20);not null;index" json:"status"`
	DueAt           *time.Time     `json:"due_at"`
	PaidAt          *time.Time     `json:"paid_at"`
	CheckoutToken   string         `gorm:"type:varchar(100);index" json:"-"`
	Notes           string         `gorm:"type:text" json:"notes"`
	CreatedAt       time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

type PaymentChannel string

const (
	PaymentChannelGateway PaymentChannel = "gateway"
	PaymentChannelManual  PaymentChannel = "manual"
)

type PaymentStatus string

const (
	PaymentStatusPending   PaymentStatus = "PENDING"
	PaymentStatusPaid      PaymentStatus = "PAID"
	PaymentStatusExpired   PaymentStatus = "EXPIRED"
	PaymentStatusFailed    PaymentStatus = "FAILED"
	PaymentStatusCancelled PaymentStatus = "CANCELLED"
)

type InvoicePayment struct {
	ID              uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	InvoiceID       uuid.UUID      `gorm:"type:uuid;not null;index" json:"invoice_id"`
	InstitutionID   uuid.UUID      `gorm:"type:uuid;not null;index" json:"institution_id"`
	Channel         PaymentChannel `gorm:"type:varchar(20);not null;index" json:"channel"`
	Method          string         `gorm:"type:varchar(50)" json:"method"`
	BankCode        string         `gorm:"type:varchar(10)" json:"bank_code"`
	ProductCode     string         `gorm:"type:varchar(50)" json:"product_code"`
	Amount          int64          `gorm:"not null" json:"amount"`
	Status          PaymentStatus  `gorm:"type:varchar(20);not null;index" json:"status"`
	ReferenceID     string         `gorm:"type:varchar(100);uniqueIndex" json:"reference_id"`
	JaxpayPaymentID string         `gorm:"type:varchar(100);index" json:"jaxpay_payment_id"`
	VANumber        string         `gorm:"type:varchar(50)" json:"va_number"`
	QRString        string         `gorm:"type:text" json:"qr_string"`
	QRURL           string         `gorm:"type:text" json:"qr_url"`
	RedirectURL     string         `gorm:"type:text" json:"redirect_url"`
	ExpiredAt       *time.Time     `json:"expired_at"`
	PaidAt          *time.Time     `json:"paid_at"`
	ProofURL        string         `gorm:"type:varchar(500)" json:"proof_url"`
	Notes           string         `gorm:"type:text" json:"notes"`
	RecordedBy      *uuid.UUID     `gorm:"type:uuid" json:"recorded_by"`
	Raw             datatypes.JSON `json:"-"`
	CreatedAt       time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
}
