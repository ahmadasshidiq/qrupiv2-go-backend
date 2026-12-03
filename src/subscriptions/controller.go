package subscriptions

import (
	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
)

const module = "subscriptions"

type Controller struct{ Service *Service }

func NewController(s *Service) *Controller { return &Controller{Service: s} }

// @Summary  Subscription state of the logged-in institution
// @Tags     Subscription API
// @Security BearerAuth
// @Router   /subscriptions/current [get]
func (c *Controller) Current(x *gin.Context) {
	v, e := c.Service.current(x)
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}

// @Summary  List subscriptions
// @Tags     Subscription API
// @Security BearerAuth
// @Router   /subscriptions [get]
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

// @Summary  Get subscription
// @Tags     Subscription API
// @Security BearerAuth
// @Router   /subscriptions/{id} [get]
func (c *Controller) GetByID(x *gin.Context) {
	v, e := c.Service.getByID(x, x.Param("id"))
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	if v == nil {
		helpers.RespondErrorData(x, module, 404, "Subscription not found", nil)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}
