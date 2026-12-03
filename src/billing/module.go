package billing_public

import (
	"clasenna-go-backend/libs/jaxpay"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterBillingPublicModule exposes the unauthenticated endpoints used by the
// company profile checkout and the JaxPay webhook. Keep the gateway's public
// route list (app/gateway) in sync with these paths.
func RegisterBillingPublicModule(r *gin.RouterGroup, db *gorm.DB) {
	c := NewController(NewService(db, jaxpay.NewFromEnv()))
	g := r.Group("/billing")
	g.GET("/payment-methods", c.PaymentMethods)
	g.POST("/checkout", c.Checkout)
	g.GET("/checkout/:id", c.Status)
	g.POST("/checkout/:id/pay", c.Pay)
	g.POST("/webhooks/jaxpay", c.Webhook)
}
