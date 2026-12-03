// Package billing holds subscription rules shared by the billing modules,
// the access middleware and user creation (student quota).
package billing

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrQuotaExceeded       = errors.New("kuota siswa langganan sudah penuh, silakan tambah kuota (add-on) terlebih dahulu")
	ErrNoActiveSubcription = errors.New("institusi belum memiliki langganan aktif")
	ErrInvoiceSettled      = errors.New("tagihan sudah lunas atau dibatalkan")
)

func GraceDays() int   { return helpers.ConfigInt("BILLING_GRACE_DAYS", 7) }
func RenewalDays() int { return helpers.ConfigInt("BILLING_RENEWAL_DAYS", 14) }

// State describes whether an institution may use write features.
type State struct {
	Managed      bool                 `json:"managed"` // false = legacy institution without any subscription
	Restricted   bool                 `json:"restricted"`
	Reason       string               `json:"reason,omitempty"`
	InGrace      bool                 `json:"in_grace"`
	DaysLeft     int                  `json:"days_left"`
	StudentCount int64                `json:"student_count"`
	Subscription *models.Subscription `json:"subscription"`
}

// CurrentSubscription returns the active subscription covering now, or the
// one with the latest end date when none covers now (e.g. in grace period).
func CurrentSubscription(db *gorm.DB, institutionID string) (*models.Subscription, error) {
	var sub models.Subscription
	now := time.Now()
	e := db.Where("institution_id = ? AND status IN ? AND start_at <= ? AND end_at >= ?", institutionID,
		[]models.SubscriptionStatus{models.SubscriptionStatusActive}, now, now).
		Order("end_at desc").First(&sub).Error
	if e == nil {
		return &sub, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	e = db.Where("institution_id = ? AND status IN ?", institutionID,
		[]models.SubscriptionStatus{models.SubscriptionStatusActive, models.SubscriptionStatusExpired}).
		Order("end_at desc").First(&sub).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &sub, e
}

func AccessState(db *gorm.DB, institutionID string) (State, error) {
	var total int64
	if e := db.Model(&models.Subscription{}).Where("institution_id = ?", institutionID).Count(&total).Error; e != nil {
		return State{}, e
	}
	if total == 0 {
		return State{}, nil
	}
	st := State{Managed: true}
	db.Model(&models.User{}).Where("institution_id = ? AND type = ? AND deleted_at IS NULL", institutionID, "student").Count(&st.StudentCount)
	sub, e := CurrentSubscription(db, institutionID)
	if e != nil {
		return st, e
	}
	if sub == nil || sub.EndAt == nil {
		st.Restricted, st.Reason = true, "Langganan belum aktif. Selesaikan pembayaran tagihan untuk mengaktifkan fitur."
		return st, nil
	}
	st.Subscription = sub
	now := time.Now()
	st.DaysLeft = int(math.Ceil(sub.EndAt.Sub(now).Hours() / 24))
	if now.After(*sub.EndAt) {
		st.InGrace = now.Before(sub.EndAt.AddDate(0, 0, GraceDays()))
		if !st.InGrace {
			st.Restricted, st.Reason = true, "Langganan telah berakhir. Lakukan pembayaran tagihan perpanjangan untuk melanjutkan."
		}
	}
	return st, nil
}

// EnsureStudentQuota blocks adding students beyond the paid quota.
// Legacy institutions (no subscription at all) are not limited.
func EnsureStudentQuota(db *gorm.DB, institutionID string, adding int) error {
	st, e := AccessState(db, institutionID)
	if e != nil || !st.Managed {
		return e
	}
	if st.Subscription == nil {
		return ErrNoActiveSubcription
	}
	if int(st.StudentCount)+adding > st.Subscription.StudentQuota {
		return fmt.Errorf("%w (terpakai %d dari %d)", ErrQuotaExceeded, st.StudentCount, st.Subscription.StudentQuota)
	}
	return nil
}

// IsReadAction reports whether a permission action only reads data.
func IsReadAction(action string) bool {
	return strings.HasPrefix(action, "get") || action == "export"
}

var billingModels = map[string]bool{"subscription-plans": true, "subscriptions": true, "invoices": true, "invoice-payments": true}

func IsBillingModel(model string) bool { return billingModels[model] }

func NewInvoiceNumber(now time.Time) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return "INV-" + now.Format("20060102") + "-" + strings.ToUpper(hex.EncodeToString(b))
}

func NewToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// AddOnAmount prorates the per-student bundle price over the remaining days.
func AddOnAmount(sub *models.Subscription, students int, now time.Time) int64 {
	if sub.StartAt == nil || sub.EndAt == nil {
		return 0
	}
	total := sub.EndAt.Sub(*sub.StartAt).Hours()
	remaining := sub.EndAt.Sub(now).Hours()
	if total <= 0 || remaining <= 0 {
		return 0
	}
	if remaining > total {
		remaining = total
	}
	return int64(math.Ceil(float64(sub.PricePerStudent*int64(students)) * remaining / total))
}

// MarkInvoicePaid applies an invoice to subscriptions. Call inside a transaction.
func MarkInvoicePaid(tx *gorm.DB, inv *models.Invoice, paidAt time.Time) error {
	claim := tx.Model(&models.Invoice{}).Where("id = ? AND status IN ?", inv.ID,
		[]models.InvoiceStatus{models.InvoiceStatusUnpaid, models.InvoiceStatusExpired}).
		Updates(map[string]any{"status": models.InvoiceStatusPaid, "paid_at": paidAt})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		return ErrInvoiceSettled // already paid or cancelled: never apply twice
	}
	var periodStart, periodEnd *time.Time
	switch inv.Type {
	case models.InvoiceTypeNew:
		if inv.SubscriptionID == nil {
			return errors.New("invoice has no subscription")
		}
		end := paidAt.AddDate(0, inv.DurationMonths, 0)
		if e := tx.Model(&models.Subscription{}).Where("id = ?", *inv.SubscriptionID).Updates(map[string]any{
			"status": models.SubscriptionStatusActive, "start_at": paidAt, "end_at": end,
		}).Error; e != nil {
			return e
		}
		periodStart, periodEnd = &paidAt, &end
		if e := activateInstitution(tx, inv.InstitutionID, *inv.SubscriptionID); e != nil {
			return e
		}
	case models.InvoiceTypeRenewal:
		start := paidAt
		var latest models.Subscription
		if e := tx.Where("institution_id = ? AND status IN ?", inv.InstitutionID,
			[]models.SubscriptionStatus{models.SubscriptionStatusActive, models.SubscriptionStatusExpired}).
			Order("end_at desc").First(&latest).Error; e == nil && latest.EndAt != nil && latest.EndAt.After(start) {
			start = *latest.EndAt
		}
		end := start.AddDate(0, inv.DurationMonths, 0)
		sub := models.Subscription{
			ID: uuid.New(), InstitutionID: inv.InstitutionID, PlanID: inv.PlanID, PlanName: inv.PlanName,
			DurationMonths: inv.DurationMonths, PricePerStudent: inv.PricePerStudent, StudentQuota: inv.StudentCount,
			StartAt: &start, EndAt: &end, Status: models.SubscriptionStatusActive,
		}
		if e := tx.Create(&sub).Error; e != nil {
			return e
		}
		periodStart, periodEnd = &start, &end
		if e := activateInstitution(tx, inv.InstitutionID, sub.ID); e != nil {
			return e
		}
	case models.InvoiceTypeAddOn:
		if e := tx.Model(&models.Subscription{}).
			Where("institution_id = ? AND status = ? AND end_at > ?", inv.InstitutionID, models.SubscriptionStatusActive, paidAt).
			Update("student_quota", gorm.Expr("student_quota + ?", inv.StudentCount)).Error; e != nil {
			return e
		}
	}
	if periodStart != nil {
		if e := tx.Model(&models.Invoice{}).Where("id = ?", inv.ID).
			Updates(map[string]any{"period_start": *periodStart, "period_end": *periodEnd}).Error; e != nil {
			return e
		}
	}
	inv.Status, inv.PaidAt = models.InvoiceStatusPaid, &paidAt
	return nil
}

func activateInstitution(tx *gorm.DB, institutionID, subscriptionID uuid.UUID) error {
	return tx.Model(&models.Institution{}).Where("id = ?", institutionID).Updates(map[string]any{
		"status": models.InstitutionStatusActive, "current_subscription_id": subscriptionID,
	}).Error
}

// CreateRenewalInvoice issues the next-period invoice using the current quota
// (including add-ons) and the plan's current price.
func CreateRenewalInvoice(tx *gorm.DB, sub *models.Subscription, planID *uuid.UUID) (*models.Invoice, error) {
	pid := sub.PlanID
	if planID != nil {
		pid = *planID
	}
	var plan models.SubscriptionPlan
	if e := tx.First(&plan, "id = ?", pid).Error; e != nil {
		return nil, fmt.Errorf("paket langganan tidak ditemukan: %w", e)
	}
	now := time.Now()
	due := now.AddDate(0, 0, 7)
	if sub.EndAt != nil && sub.EndAt.After(now) {
		due = *sub.EndAt
	}
	inv := &models.Invoice{
		ID: uuid.New(), Number: NewInvoiceNumber(now), InstitutionID: sub.InstitutionID, SubscriptionID: &sub.ID,
		PlanID: plan.ID, PlanName: plan.Name, Type: models.InvoiceTypeRenewal, StudentCount: sub.StudentQuota,
		DurationMonths: plan.DurationMonths, PricePerStudent: plan.PricePerStudent,
		Amount: plan.PricePerStudent * int64(sub.StudentQuota), Status: models.InvoiceStatusUnpaid, DueAt: &due,
	}
	return inv, tx.Create(inv).Error
}

// RunMaintenance expires subscriptions/invoices and issues renewal invoices.
func RunMaintenance(db *gorm.DB) error {
	now := time.Now()
	if e := db.Model(&models.Subscription{}).Where("status = ? AND end_at < ?", models.SubscriptionStatusActive, now).
		Update("status", models.SubscriptionStatusExpired).Error; e != nil {
		return e
	}
	if e := db.Model(&models.Invoice{}).Where("status = ? AND type IN ? AND due_at < ?", models.InvoiceStatusUnpaid,
		[]models.InvoiceType{models.InvoiceTypeNew, models.InvoiceTypeAddOn}, now).
		Update("status", models.InvoiceStatusExpired).Error; e != nil {
		return e
	}
	var subs []models.Subscription
	e := db.Raw(`SELECT s.* FROM subscriptions s
		WHERE s.deleted_at IS NULL AND s.status IN ('active','expired')
		AND s.end_at <= ? AND s.end_at >= ?
		AND NOT EXISTS (SELECT 1 FROM subscriptions n WHERE n.institution_id = s.institution_id AND n.deleted_at IS NULL
			AND n.status IN ('active','expired') AND n.end_at > s.end_at)
		AND NOT EXISTS (SELECT 1 FROM invoices i WHERE i.subscription_id = s.id AND i.type = 'renewal'
			AND i.deleted_at IS NULL AND i.status IN ('unpaid','paid'))`,
		now.AddDate(0, 0, RenewalDays()), now.AddDate(0, 0, -GraceDays()*4)).Scan(&subs).Error
	if e != nil {
		return e
	}
	for i := range subs {
		if _, e := CreateRenewalInvoice(db, &subs[i], nil); e != nil {
			return e
		}
	}
	return nil
}
