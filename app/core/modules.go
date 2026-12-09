package main

import (
	kafkalib "clasenna-go-backend/libs/kafka"
	billingpublic "clasenna-go-backend/src/billing"
	bullyingreports "clasenna-go-backend/src/bullying-reports"
	"clasenna-go-backend/src/institutions"
	invoicepayments "clasenna-go-backend/src/invoice-payments"
	"clasenna-go-backend/src/invoices"
	legaldocuments "clasenna-go-backend/src/legal-documents"
	"clasenna-go-backend/src/roles"
	sosalerts "clasenna-go-backend/src/sos-alerts"
	subscriptionplans "clasenna-go-backend/src/subscription-plans"
	"clasenna-go-backend/src/subscriptions"
	"clasenna-go-backend/src/users"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterAllModules(router *gin.RouterGroup, db *gorm.DB, producer kafkalib.Producer, topic string) {
	institutions.RegisterInstitutionsModule(router, db)
	users.RegisterUserModule(router, db, users.KafkaEventPublisher{Producer: producer, Topic: topic})
	roles.RegisterRoleModule(router, db)
	legaldocuments.RegisterLegalDocumentModule(router, db)
	subscriptionplans.RegisterSubscriptionPlanModule(router, db)
	subscriptions.RegisterSubscriptionModule(router, db)
	invoices.RegisterInvoiceModule(router, db)
	invoicepayments.RegisterInvoicePaymentModule(router, db)
	billingpublic.RegisterBillingPublicModule(router, db)
	sosalerts.RegisterSosAlertModule(router, db)
	bullyingreports.RegisterBullyingReportModule(router, db)
}
