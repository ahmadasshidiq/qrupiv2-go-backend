package quizimports

import (
	"errors"
	"net/http"
	"strconv"

	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
)

const modelName = "quiz import"

type QuizImportController struct {
	service *QuizImportService
}

func NewQuizImportController(service *QuizImportService) *QuizImportController {
	return &QuizImportController{service}
}

// @Summary      Import quiz questions from PDF or scanned images
// @Description  Extracts questions, types, options, explicit answer keys, points and figures. Answers are left empty when the document does not state them.
// @Tags         Quiz Import API
// @Accept       multipart/form-data
// @Param        files           formData  file  true   "PDF, JPG or PNG files (repeatable)"
// @Param        default_points  formData  int   false  "Points used when the document has none (default 1)"
// @Security     BearerAuth
// @Router       /quizzes/import-questions [post]
func (c *QuizImportController) ImportQuestions(ctx *gin.Context) {
	form, err := ctx.MultipartForm()
	if err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, errors.New("file is required"))
		return
	}
	files := append(form.File["files"], form.File["file"]...)
	defaultPoints, err := strconv.Atoi(ctx.PostForm("default_points"))
	if err != nil || defaultPoints < 1 {
		defaultPoints = 1
	}
	result, err := c.service.importQuestions(ctx.Request.Context(), files, defaultPoints)
	if err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	helpers.RespondSuccess(ctx, modelName, http.StatusOK, result)
}
