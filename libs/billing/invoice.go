package billing

import (
	"errors"
	"fmt"
	"time"

	"clasenna-go-backend/libs/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func ActivePlan(tx *gorm.DB, planID string) (*models.SubscriptionPlan, error) {
	var plan models.SubscriptionPlan
	if e := tx.First(&plan, "id = ? AND is_active = ?", planID, true).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, errors.New("paket langganan tidak ditemukan atau tidak aktif")
		}
		return nil, e
	}
	return &plan, nil
}

func validateStudents(plan *models.SubscriptionPlan, students int) error {
	if students < plan.MinStudents {
		return fmt.Errorf("jumlah siswa minimal %d untuk paket %s", plan.MinStudents, plan.Name)
	}
	return nil
}

// CreateNewInvoice creates a pending subscription and its first invoice.
// The subscription becomes active when the invoice is paid.
func CreateNewInvoice(tx *gorm.DB, institutionID uuid.UUID, plan *models.SubscriptionPlan, students int, notes string) (*models.Invoice, error) {
	if e := validateStudents(plan, students); e != nil {
		return nil, e
	}
	sub := models.Subscription{
		ID: uuid.New(), InstitutionID: institutionID, PlanID: plan.ID, PlanName: plan.Name, DurationMonths: plan.DurationMonths,
		PricePerStudent: plan.PricePerStudent, StudentQuota: students, Status: models.SubscriptionStatusPending,
	}
	if e := tx.Create(&sub).Error; e != nil {
		return nil, e
	}
	now := time.Now()
	due := now.AddDate(0, 0, 7)
	inv := &models.Invoice{
		ID: uuid.New(), Number: NewInvoiceNumber(now), InstitutionID: institutionID, SubscriptionID: &sub.ID,
		PlanID: plan.ID, PlanName: plan.Name, Type: models.InvoiceTypeNew, StudentCount: students,
		DurationMonths: plan.DurationMonths, PricePerStudent: plan.PricePerStudent,
		Amount: plan.PricePerStudent * int64(students), Status: models.InvoiceStatusUnpaid, DueAt: &due, Notes: notes,
	}
	return inv, tx.Create(inv).Error
}

// CreateAddOnInvoice bills extra students for the rest of the running period.
// The quota is raised when the invoice is paid; the next renewal uses the new total.
func CreateAddOnInvoice(tx *gorm.DB, institutionID string, students int, notes string) (*models.Invoice, error) {
	if students < 1 {
		return nil, errors.New("jumlah siswa tambahan minimal 1")
	}
	sub, e := CurrentSubscription(tx, institutionID)
	if e != nil {
		return nil, e
	}
	now := time.Now()
	if sub == nil || sub.Status != models.SubscriptionStatusActive || sub.EndAt == nil || !sub.EndAt.After(now) {
		return nil, errors.New("add-on hanya bisa dibuat saat langganan masih aktif")
	}
	amount := AddOnAmount(sub, students, now)
	if amount <= 0 {
		return nil, errors.New("periode langganan sudah berakhir")
	}
	due := now.AddDate(0, 0, 7)
	if sub.EndAt.Before(due) {
		due = *sub.EndAt
	}
	inv := &models.Invoice{
		ID: uuid.New(), Number: NewInvoiceNumber(now), InstitutionID: sub.InstitutionID, SubscriptionID: &sub.ID,
		PlanID: sub.PlanID, PlanName: sub.PlanName, Type: models.InvoiceTypeAddOn, StudentCount: students,
		DurationMonths: sub.DurationMonths, PricePerStudent: sub.PricePerStudent, Amount: amount,
		PeriodStart: &now, PeriodEnd: sub.EndAt, Status: models.InvoiceStatusUnpaid, DueAt: &due, Notes: notes,
	}
	return inv, tx.Create(inv).Error
}

// RenewalInvoice returns the open renewal invoice for the institution's latest
// subscription, creating one (optionally with another plan) when needed.
func RenewalInvoice(tx *gorm.DB, institutionID string, planID *uuid.UUID) (*models.Invoice, error) {
	var latest models.Subscription
	if e := tx.Where("institution_id = ? AND status IN ?", institutionID,
		[]models.SubscriptionStatus{models.SubscriptionStatusActive, models.SubscriptionStatusExpired}).
		Order("end_at desc").First(&latest).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, errors.New("belum ada langganan yang bisa diperpanjang")
		}
		return nil, e
	}
	var open models.Invoice
	e := tx.Where("subscription_id = ? AND type = ? AND status = ?", latest.ID, models.InvoiceTypeRenewal, models.InvoiceStatusUnpaid).First(&open).Error
	if e == nil {
		if planID == nil || *planID == open.PlanID {
			return &open, nil
		}
		if e := tx.Model(&open).Update("status", models.InvoiceStatusCancelled).Error; e != nil {
			return nil, e
		}
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	if planID != nil {
		if _, e := ActivePlan(tx, planID.String()); e != nil {
			return nil, e
		}
	}
	return CreateRenewalInvoice(tx, &latest, planID)
}
