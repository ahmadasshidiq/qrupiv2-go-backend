package bullying_reports

import (
	"errors"
	"net/http"

	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
)

const modelName = "bullying-reports"

type Controller struct{ Service *Service }

func NewController(service *Service) *Controller { return &Controller{Service: service} }

func respond(ctx *gin.Context, status int, data interface{}, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		helpers.RespondErrorData(ctx, modelName, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		helpers.RespondErrorData(ctx, modelName, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrInvalid):
		helpers.RespondErrorData(ctx, modelName, http.StatusBadRequest, err.Error(), nil)
	case err != nil:
		helpers.RespondError(ctx, modelName, http.StatusInternalServerError, err)
	default:
		helpers.RespondSuccess(ctx, modelName, status, data)
	}
}

func (c *Controller) GetAll(ctx *gin.Context) {
	var dto DefaultFindDTO
	if err := ctx.ShouldBindQuery(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.getAll(ctx, dto)
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) GetByID(ctx *gin.Context) {
	result, err := c.Service.getByID(ctx, ctx.Param("id"))
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) Create(ctx *gin.Context) {
	var dto CreateDTO
	if err := ctx.ShouldBind(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.create(ctx, dto)
	respond(ctx, http.StatusCreated, result, err)
}

func (c *Controller) Invite(ctx *gin.Context) {
	var dto InviteDTO
	if err := ctx.ShouldBindJSON(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.invite(ctx, ctx.Param("id"), dto)
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) Assess(ctx *gin.Context) {
	var dto AssessDTO
	if err := ctx.ShouldBindJSON(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.assess(ctx, ctx.Param("id"), dto)
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) UpdateStatus(ctx *gin.Context) {
	var dto StatusDTO
	if err := ctx.ShouldBind(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.updateStatus(ctx, ctx.Param("id"), dto)
	respond(ctx, http.StatusOK, result, err)
}
