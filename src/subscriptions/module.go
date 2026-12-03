package subscriptions

import (
	"clasenna-go-backend/libs/cryptography"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterSubscriptionModule(r *gin.RouterGroup, db *gorm.DB) {
	c := NewController(NewService(db))
	p := cryptography.AccessMiddleware{DB: db}
	g := r.Group("/subscriptions")
	g.Use(cryptography.JWTMiddleware(db))
	// Any logged-in institution user may read its own state (used for the CRM warning banner).
	g.GET("/current", c.Current)
	g.GET("", p.Handler("subscriptions", "get-all"), c.GetAll)
	g.GET("/:id", p.Handler("subscriptions", "get-by-id"), c.GetByID)
}
