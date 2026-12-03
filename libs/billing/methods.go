package billing

import (
	"context"
	"strings"

	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/jaxpay"
)

type DirectDebitProduct struct {
	ProductCode string `json:"product_code"`
	Name        string `json:"name"`
}

type PaymentMethods struct {
	VABanks            []jaxpay.VABank      `json:"va_banks"`
	DirectDebitProduct []DirectDebitProduct `json:"direct_debit_products"`
}

// directDebitProducts reads BILLING_DIRECT_DEBIT_PRODUCTS ("CODE:Name,CODE:Name");
// JaxPay has no listing endpoint for them.
func directDebitProducts() []DirectDebitProduct {
	var out []DirectDebitProduct
	for _, item := range helpers.ConfigStrings("BILLING_DIRECT_DEBIT_PRODUCTS", "GOPAYLINK:GoPay") {
		code, name, ok := strings.Cut(strings.TrimSpace(item), ":")
		if !ok || code == "" {
			continue
		}
		out = append(out, DirectDebitProduct{ProductCode: code, Name: name})
	}
	return out
}

func AvailablePaymentMethods(ctx context.Context, client *jaxpay.Client) (*PaymentMethods, error) {
	banks, e := client.VABanks(ctx)
	if e != nil {
		return nil, e
	}
	return &PaymentMethods{VABanks: banks, DirectDebitProduct: directDebitProducts()}, nil
}
