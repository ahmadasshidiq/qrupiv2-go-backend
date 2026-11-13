package quizimports

import (
	"clasenna-go-backend/libs/cryptography"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterQuizImportModule(router *gin.RouterGroup, db *gorm.DB) {
	controller := NewQuizImportController(NewQuizImportService())

	group := router.Group("/quizzes")
	group.Use(cryptography.JWTMiddleware(db))
	group.POST("/import-questions", controller.ImportQuestions)
}
