package invoice_payments

import (
	"clasenna-go-backend/libs/cryptography"
	"clasenna-go-backend/libs/jaxpay"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterInvoicePaymentModule(r *gin.RouterGroup, db *gorm.DB) {
	c := NewController(NewService(db, jaxpay.NewFromEnv()))
	p := cryptography.AccessMiddleware{DB: db}
	g := r.Group("/invoice-payments")
	g.Use(cryptography.JWTMiddleware(db))
	g.GET("", p.Handler("invoice-payments", "get-all"), c.GetAll)
	g.GET("/:id", p.Handler("invoice-payments", "get-by-id"), c.GetByID)
	g.POST("/:id/sync", p.Handler("invoice-payments", "get-by-id"), c.Sync)
}
