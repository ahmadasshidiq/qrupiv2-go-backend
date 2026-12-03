package invoices

import (
	"errors"
	"net/http"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"

	"github.com/gin-gonic/gin"
)

const module = "invoices"

type Controller struct{ Service *Service }

func NewController(s *Service) *Controller { return &Controller{Service: s} }

func respond(x *gin.Context, status int, v interface{}, e error) {
	if e == nil {
		helpers.RespondSuccess(x, module, status, v)
		return
	}
	var api *jaxpay.APIError
	switch {
	case errors.Is(e, errNotFound):
		helpers.RespondErrorData(x, module, http.StatusNotFound, "Invoice not found", nil)
	case errors.Is(e, errStaffOnly):
		helpers.RespondError(x, module, http.StatusForbidden, e)
	case errors.As(e, &api):
		helpers.RespondError(x, module, http.StatusBadGateway, errors.New("payment gateway: "+api.Message))
	default: // business-rule violations (quota, plan, status) are client errors

		helpers.RespondError(x, module, http.StatusBadRequest, e)
	}
}

// @Summary  List invoices (scoped to the caller's institution)
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices [get]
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

// @Summary  Invoice detail with its payments
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/{id} [get]
func (c *Controller) GetByID(x *gin.Context) {
	v, e := c.Service.getByID(x, x.Param("id"))
	respond(x, 200, v, e)
}

// @Summary  Create invoice for an institution (Qrupi staff)
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices [post]
func (c *Controller) Create(x *gin.Context) {
	var d CreateDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.create(x, d)
	respond(x, http.StatusCreated, v, e)
}

// @Summary  Get or create the renewal invoice of the caller's institution
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/renewal [post]
func (c *Controller) Renewal(x *gin.Context) {
	var d RenewalDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.renewal(x, d)
	respond(x, http.StatusCreated, v, e)
}

// @Summary  Create an add-on invoice for extra students
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/add-on [post]
func (c *Controller) AddOn(x *gin.Context) {
	var d AddOnDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.addOn(x, d)
	respond(x, http.StatusCreated, v, e)
}

// @Summary  Available VA banks and direct-debit products
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/payment-methods [get]
func (c *Controller) PaymentMethods(x *gin.Context) {
	v, e := billing.AvailablePaymentMethods(x.Request.Context(), c.Service.JaxPay)
	respond(x, 200, v, e)
}

// @Summary  Pay an invoice through JaxPay (QRIS, VA, direct debit)
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/{id}/pay [post]
func (c *Controller) Pay(x *gin.Context) {
	var d PayDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.pay(x, x.Param("id"), d)
	respond(x, http.StatusCreated, v, e)
}

// @Summary  Record a manual bank-transfer payment (multipart, optional proof "file")
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/{id}/manual-payments [post]
func (c *Controller) ManualPayment(x *gin.Context) {
	var d ManualPaymentDTO
	if e := x.ShouldBind(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	file, header, e := x.Request.FormFile("file")
	if e != nil && !errors.Is(e, http.ErrMissingFile) {
		helpers.RespondError(x, module, 400, e)
		return
	}
	if file != nil {
		defer file.Close()
	}
	v, e := c.Service.manualPayment(x, x.Param("id"), d, file, header)
	respond(x, http.StatusCreated, v, e)
}

// @Summary  Cancel an unpaid invoice
// @Tags     Invoice API
// @Security BearerAuth
// @Router   /invoices/{id}/cancel [post]
func (c *Controller) Cancel(x *gin.Context) {
	v, e := c.Service.cancel(x, x.Param("id"))
	respond(x, 200, v, e)
}
