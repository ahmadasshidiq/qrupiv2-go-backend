package sos_alerts

import (
	"clasenna-go-backend/libs/cryptography"
	"clasenna-go-backend/libs/notifications"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterSosAlertModule(router *gin.RouterGroup, db *gorm.DB) {
	controller := NewController(NewService(db, notifications.NewPublisherFromEnv()))
	group := router.Group("/sos-alerts")
	group.Use(cryptography.JWTMiddleware(db))
	group.GET("", controller.GetAll)
	group.GET("/active", controller.GetActive)
	group.GET("/:id", controller.GetByID)
	group.POST("", controller.Create)
	group.POST("/:id/cancel", controller.Cancel)
	group.POST("/:id/respond", controller.Respond)
	group.POST("/:id/resolve", controller.Resolve)
}
