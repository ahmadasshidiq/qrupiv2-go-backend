package bullying_reports

import (
	"clasenna-go-backend/libs/cryptography"
	"clasenna-go-backend/libs/notifications"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterBullyingReportModule(router *gin.RouterGroup, db *gorm.DB) {
	controller := NewController(NewService(db, notifications.NewPublisherFromEnv()))
	group := router.Group("/bullying-reports")
	group.Use(cryptography.JWTMiddleware(db))
	group.GET("", controller.GetAll)
	group.GET("/:id", controller.GetByID)
	group.POST("", controller.Create)
	group.POST("/:id/invite", controller.Invite)
	group.POST("/:id/assess", controller.Assess)
	group.POST("/:id/status", controller.UpdateStatus)
}
