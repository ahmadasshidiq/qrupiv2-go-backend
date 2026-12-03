package invoice_payments

import (
	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
)

const module = "invoice-payments"

type Controller struct{ Service *Service }

func NewController(s *Service) *Controller { return &Controller{Service: s} }

// @Summary  Payment history (gateway and manual)
// @Tags     Invoice Payment API
// @Security BearerAuth
// @Router   /invoice-payments [get]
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

// @Summary  Payment detail
// @Tags     Invoice Payment API
// @Security BearerAuth
// @Router   /invoice-payments/{id} [get]
func (c *Controller) GetByID(x *gin.Context) {
	v, e := c.Service.getByID(x, x.Param("id"))
	if e != nil {
		helpers.RespondError(x, module, 500, e)
		return
	}
	if v == nil {
		helpers.RespondErrorData(x, module, 404, "Payment not found", nil)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}

// @Summary  Re-check a pending gateway payment at JaxPay
// @Tags     Invoice Payment API
// @Security BearerAuth
// @Router   /invoice-payments/{id}/sync [post]
func (c *Controller) Sync(x *gin.Context) {
	v, e := c.Service.sync(x, x.Param("id"))
	if e != nil {
		helpers.RespondError(x, module, 502, e)
		return
	}
	if v == nil {
		helpers.RespondErrorData(x, module, 404, "Payment not found", nil)
		return
	}
	helpers.RespondSuccess(x, module, 200, v)
}
