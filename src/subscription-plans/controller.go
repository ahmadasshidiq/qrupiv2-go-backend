package subscription_plans

import (
	"net/http"

	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
)

const module = "subscription-plans"

type Controller struct{ Service *Service }

func NewController(s *Service) *Controller { return &Controller{Service: s} }

// @Summary  List active plans (public, for the company profile)
// @Tags     Subscription Plan API
// @Router   /billing/plans [get]
func (c *Controller) GetPublic(x *gin.Context) {
	v, e := c.Service.getPublic()
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}

// @Summary  List plans
// @Tags     Subscription Plan API
// @Security BearerAuth
// @Router   /subscription-plans [get]
func (c *Controller) GetAll(x *gin.Context) {
	var d DefaultFindDTO
	if e := x.ShouldBindQuery(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.getAll(x, d)
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}

// @Summary  Get plan
// @Tags     Subscription Plan API
// @Security BearerAuth
// @Router   /subscription-plans/{id} [get]
func (c *Controller) GetByID(x *gin.Context) {
	v, e := c.Service.getByID(x.Param("id"))
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	if v == nil {
		helpers.RespondErrorData(x, module, 404, "Subscription plan not found", nil)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}

// @Summary  Create plan
// @Tags     Subscription Plan API
// @Security BearerAuth
// @Router   /subscription-plans [post]
func (c *Controller) Create(x *gin.Context) {
	var d CreateDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.create(d)
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	helpers.RespondSuccess(x, module, http.StatusCreated, v)
}

// @Summary  Update plan
// @Tags     Subscription Plan API
// @Security BearerAuth
// @Router   /subscription-plans/{id} [put]
func (c *Controller) Update(x *gin.Context) {
	var d UpdateDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.update(x.Param("id"), d)
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	if v == nil {
		helpers.RespondErrorData(x, module, 404, "Subscription plan not found", nil)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}

// @Summary  Archive plan
// @Tags     Subscription Plan API
// @Security BearerAuth
// @Router   /subscription-plans/{id}/archived [delete]
func (c *Controller) Archive(x *gin.Context) { helpers.HandleRemove(x, module, c.Service.archive) }

// @Summary  Delete plan permanently
// @Tags     Subscription Plan API
// @Security BearerAuth
// @Router   /subscription-plans/{id} [delete]
func (c *Controller) Delete(x *gin.Context) { helpers.HandleRemove(x, module, c.Service.delete) }
