package sos_alerts

import (
	"errors"
	"net/http"

	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
)

const modelName = "sos-alerts"

type Controller struct{ Service *Service }

func NewController(service *Service) *Controller { return &Controller{Service: service} }

func respond(ctx *gin.Context, status int, data interface{}, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		helpers.RespondErrorData(ctx, modelName, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		helpers.RespondErrorData(ctx, modelName, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrInvalidState):
		helpers.RespondErrorData(ctx, modelName, http.StatusConflict, err.Error(), nil)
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

func (c *Controller) GetActive(ctx *gin.Context) {
	result, err := c.Service.getActive(ctx)
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) GetByID(ctx *gin.Context) {
	result, err := c.Service.getByID(ctx, ctx.Param("id"))
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) Create(ctx *gin.Context) {
	var dto CreateDTO
	if err := ctx.ShouldBindJSON(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.create(ctx, dto)
	respond(ctx, http.StatusCreated, result, err)
}

func (c *Controller) Cancel(ctx *gin.Context) {
	result, err := c.Service.cancel(ctx, ctx.Param("id"))
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) Respond(ctx *gin.Context) {
	result, err := c.Service.respond(ctx, ctx.Param("id"))
	respond(ctx, http.StatusOK, result, err)
}

func (c *Controller) Resolve(ctx *gin.Context) {
	var dto ResolveDTO
	if err := ctx.ShouldBindJSON(&dto); err != nil {
		helpers.RespondError(ctx, modelName, http.StatusBadRequest, err)
		return
	}
	result, err := c.Service.resolve(ctx, ctx.Param("id"), dto)
	respond(ctx, http.StatusOK, result, err)
}
