package main

import (
	"context"
	"log/slog"
	"time"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"

	"gorm.io/gorm"
)

// runBillingMaintenance expires subscriptions/invoices and issues renewal
// invoices periodically. It is idempotent, so running it on several core
// replicas only repeats no-op work.
func runBillingMaintenance(ctx context.Context, db *gorm.DB, logger *slog.Logger) {
	interval := helpers.ConfigDuration("BILLING_MAINTENANCE_INTERVAL", time.Hour)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := billing.RunMaintenance(db.WithContext(ctx)); err != nil {
			logger.Error("billing maintenance failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
