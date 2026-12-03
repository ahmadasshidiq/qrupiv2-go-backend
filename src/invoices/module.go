package invoices

import (
	"clasenna-go-backend/libs/cryptography"
	"clasenna-go-backend/libs/jaxpay"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterInvoiceModule(r *gin.RouterGroup, db *gorm.DB) {
	c := NewController(NewService(db, jaxpay.NewFromEnv()))
	p := cryptography.AccessMiddleware{DB: db}
	g := r.Group("/invoices")
	g.Use(cryptography.JWTMiddleware(db))
	g.GET("", p.Handler("invoices", "get-all"), c.GetAll)
	g.GET("/payment-methods", p.Handler("invoices", "pay"), c.PaymentMethods)
	g.GET("/:id", p.Handler("invoices", "get-by-id"), c.GetByID)
	g.POST("", p.Handler("invoices", "create"), c.Create)
	g.POST("/renewal", p.Handler("invoices", "renew"), c.Renewal)
	g.POST("/add-on", p.Handler("invoices", "add-on"), c.AddOn)
	g.POST("/:id/pay", p.Handler("invoices", "pay"), c.Pay)
	g.POST("/:id/manual-payments", p.Handler("invoices", "record-payment"), c.ManualPayment)
	g.POST("/:id/cancel", p.Handler("invoices", "cancel"), c.Cancel)
}
