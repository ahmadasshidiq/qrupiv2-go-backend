package subscription_plans

import (
	"clasenna-go-backend/libs/cryptography"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterSubscriptionPlanModule(r *gin.RouterGroup, db *gorm.DB) {
	c := NewController(NewService(db))
	p := cryptography.AccessMiddleware{DB: db}

	r.GET("/billing/plans", c.GetPublic)

	g := r.Group("/subscription-plans")
	g.Use(cryptography.JWTMiddleware(db))
	g.GET("", p.Handler("subscription-plans", "get-all"), c.GetAll)
	g.GET("/:id", p.Handler("subscription-plans", "get-by-id"), c.GetByID)
	g.POST("", p.Handler("subscription-plans", "create"), c.Create)
	g.PUT("/:id", p.Handler("subscription-plans", "update"), c.Update)
	g.PATCH("/:id", p.Handler("subscription-plans", "update"), c.Update)
	g.DELETE("/:id/archived", p.Handler("subscription-plans", "archive"), c.Archive)
	g.DELETE("/:id", p.Handler("subscription-plans", "delete"), c.Delete)
}
