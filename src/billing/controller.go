package billing_public

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"

	"github.com/gin-gonic/gin"
)

const module = "billing"

type Controller struct{ Service *Service }

func NewController(s *Service) *Controller { return &Controller{Service: s} }

func respond(x *gin.Context, status int, v interface{}, e error) {
	var api *jaxpay.APIError
	switch {
	case e == nil:
		helpers.RespondSuccess(x, module, status, v)
	case errors.Is(e, errNotFound):
		helpers.RespondErrorData(x, module, http.StatusNotFound, "Checkout not found", nil)
	case errors.Is(e, errEmailInUse), errors.Is(e, errNameInUse):
		helpers.RespondError(x, module, http.StatusConflict, e)
	case errors.As(e, &api):
		// Registration may already exist: return it so the buyer can retry another method.
		helpers.RespondErrorData(x, module, http.StatusBadGateway, v, errors.New("payment gateway: "+api.Message))
	default:
		helpers.RespondError(x, module, http.StatusBadRequest, e)
	}
}

// @Summary  Available VA banks and direct-debit products (public)
// @Tags     Billing Public API
// @Router   /billing/payment-methods [get]
func (c *Controller) PaymentMethods(x *gin.Context) {
	v, e := billing.AvailablePaymentMethods(x.Request.Context(), c.Service.JaxPay)
	respond(x, 200, v, e)
}

// @Summary  Register a school (JSON or multipart with "logo") and optionally start its first payment (public)
// @Tags     Billing Public API
// @Router   /billing/checkout [post]
func (c *Controller) Checkout(x *gin.Context) {
	var d CheckoutDTO
	if e := x.ShouldBind(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	logo, header, e := x.Request.FormFile("logo")
	if e != nil && !errors.Is(e, http.ErrMissingFile) && !errors.Is(e, http.ErrNotMultipart) {
		helpers.RespondError(x, module, 400, e)
		return
	}
	if logo != nil {
		defer logo.Close()
		if header.Size > 2<<20 {
			helpers.RespondError(x, module, 400, errors.New("ukuran logo maksimal 2 MB"))
			return
		}
	}
	v, e := c.Service.checkout(x.Request.Context(), d, logo, header)
	if e != nil && v != nil {
		// Registration succeeded but the payment could not start: hand back the
		// checkout token so the buyer can retry from the status page.
		helpers.RespondErrorData(x, module, http.StatusBadGateway, v, errors.New("pendaftaran berhasil, namun pembayaran belum dapat dibuat. Silakan coba metode lain"))
		return
	}
	respond(x, http.StatusCreated, v, e)
}

// @Summary  Checkout status (public, needs checkout token)
// @Tags     Billing Public API
// @Router   /billing/checkout/{id} [get]
func (c *Controller) Status(x *gin.Context) {
	var d TokenDTO
	if e := x.ShouldBindQuery(&d); e != nil {
		helpers.RespondErrorData(x, module, http.StatusNotFound, "Checkout not found", nil)
		return
	}
	v, e := c.Service.status(x.Request.Context(), x.Param("id"), d.Token)
	respond(x, 200, v, e)
}

// @Summary  Retry payment with another method (public, needs checkout token)
// @Tags     Billing Public API
// @Router   /billing/checkout/{id}/pay [post]
func (c *Controller) Pay(x *gin.Context) {
	var t TokenDTO
	if e := x.ShouldBindQuery(&t); e != nil {
		helpers.RespondErrorData(x, module, http.StatusNotFound, "Checkout not found", nil)
		return
	}
	var d PayDTO
	if e := x.ShouldBindJSON(&d); e != nil {
		helpers.RespondError(x, module, 400, e)
		return
	}
	v, e := c.Service.pay(x.Request.Context(), x.Param("id"), t.Token, d)
	respond(x, http.StatusCreated, v, e)
}

// @Summary  JaxPay webhook receiver (signature verified)
// @Tags     Billing Public API
// @Router   /billing/webhooks/jaxpay [post]
func (c *Controller) Webhook(x *gin.Context) {
	body, e := io.ReadAll(io.LimitReader(x.Request.Body, 1<<20))
	if e != nil {
		x.JSON(http.StatusBadRequest, gin.H{"success": false})
		return
	}
	e = c.Service.webhook(x.Request.Context(), x.GetHeader("X-JaxPay-Timestamp"), x.GetHeader("X-JaxPay-Signature"), body)
	if e != nil {
		slog.WarnContext(x.Request.Context(), "jaxpay webhook rejected", "event", x.GetHeader("X-JaxPay-Event"), "error", e)
		x.JSON(http.StatusUnauthorized, gin.H{"success": false})
		return
	}
	x.JSON(http.StatusOK, gin.H{"success": true})
}
