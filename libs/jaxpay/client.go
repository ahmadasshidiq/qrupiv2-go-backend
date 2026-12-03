// Package jaxpay is the server-side client for the JaxPay payment gateway.
// Credentials never leave the backend; browsers only talk to Qrupi.
package jaxpay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"clasenna-go-backend/libs/helpers"
)

const maxWebhookSkew = 5 * time.Minute

type Client struct {
	BaseURL       string
	APIKey        string
	APISecret     string
	WebhookSecret string
	HTTP          *http.Client
}

func NewFromEnv() *Client {
	return &Client{
		BaseURL:       strings.TrimRight(helpers.ConfigString("JAXPAY_BASE_URL", "https://jaxpay.jaxergrup.com/api/v1"), "/"),
		APIKey:        helpers.ConfigString("JAXPAY_API_KEY", ""),
		APISecret:     helpers.ConfigString("JAXPAY_API_SECRET", ""),
		WebhookSecret: helpers.ConfigString("JAXPAY_WEBHOOK_SECRET", ""),
		HTTP:          &http.Client{Timeout: 30 * time.Second},
	}
}

type CreatePaymentRequest struct {
	ReferenceID    string         `json:"reference_id"`
	Method         string         `json:"method"`
	Amount         int64          `json:"amount"`
	CustomerName   string         `json:"customer_name"`
	CustomerEmail  string         `json:"customer_email,omitempty"`
	CustomerPhone  string         `json:"customer_phone,omitempty"`
	BankCode       string         `json:"bank_code,omitempty"`
	ProductCode    string         `json:"product_code,omitempty"`
	ReturnURL      string         `json:"return_url,omitempty"`
	Description    string         `json:"description,omitempty"`
	ExpiredMinutes int            `json:"expired_minutes,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
}

type Payment struct {
	ID          string     `json:"id"`
	ReferenceID string     `json:"reference_id"`
	Method      string     `json:"method"`
	Amount      int64      `json:"amount"`
	Status      string     `json:"status"`
	VANumber    *string    `json:"va_number"`
	BankCode    *string    `json:"bank_code"`
	ProductCode *string    `json:"product_code"`
	RedirectURL *string    `json:"redirect_url"`
	QRString    *string    `json:"qr_string"`
	QRURL       *string    `json:"qr_url"`
	ExpiredAt   *time.Time `json:"expired_at"`
	PaidAt      *time.Time `json:"paid_at"`
}

type VABank struct {
	BankCode    string `json:"bank_code"`
	Name        string `json:"name"`
	ProductCode string `json:"product_code"`
}

type WebhookEvent struct {
	Event string `json:"event"`
	Data  struct {
		ID          string          `json:"id"`
		ReferenceID string          `json:"reference_id"`
		Method      string          `json:"method"`
		Amount      int64           `json:"amount"`
		Status      string          `json:"status"`
		PaidAt      *time.Time      `json:"paid_at"`
		Metadata    json.RawMessage `json:"metadata"`
	} `json:"data"`
}

// APIError carries the HTTP status and message returned by JaxPay.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("jaxpay: %d %s", e.Status, e.Message) }

func (c *Client) CreatePayment(ctx context.Context, req CreatePaymentRequest) (*Payment, error) {
	var v Payment
	return &v, c.do(ctx, http.MethodPost, "/payments", req, &v)
}

func (c *Client) GetPayment(ctx context.Context, id string) (*Payment, error) {
	var v Payment
	return &v, c.do(ctx, http.MethodGet, "/payments/"+url.PathEscape(id), nil, &v)
}

func (c *Client) VABanks(ctx context.Context) ([]VABank, error) {
	var v []VABank
	return v, c.do(ctx, http.MethodGet, "/payments/va-banks", nil, &v)
}

// VerifyWebhook checks X-JaxPay-Signature = hex(HMAC-SHA256(secret, ts + "." + body)).
func (c *Client) VerifyWebhook(timestamp, signature string, body []byte) error {
	if c.WebhookSecret == "" {
		return errors.New("jaxpay webhook secret is not configured")
	}
	sec, e := strconv.ParseInt(timestamp, 10, 64)
	if e != nil {
		return errors.New("invalid webhook timestamp")
	}
	if skew := time.Since(time.Unix(sec, 0)); skew > maxWebhookSkew || skew < -maxWebhookSkew {
		return errors.New("webhook timestamp outside allowed window")
	}
	expected := sign(c.WebhookSecret, timestamp+"."+string(body))
	if !hmac.Equal([]byte(expected), []byte(strings.ToLower(signature))) {
		return errors.New("invalid webhook signature")
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, payload any, out any) error {
	if c.APIKey == "" || c.APISecret == "" {
		return errors.New("jaxpay credentials are not configured")
	}
	var body []byte
	if payload != nil {
		var e error
		if body, e = json.Marshal(payload); e != nil {
			return e
		}
	}
	full := c.BaseURL + path
	u, e := url.Parse(full)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, method, full, bytes.NewReader(body))
	if e != nil {
		return e
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.APIKey)
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Signature", sign(c.APISecret, ts+"."+method+"."+u.RequestURI()+"."+string(body)))

	res, e := c.HTTP.Do(req)
	if e != nil {
		return fmt.Errorf("jaxpay unreachable: %w", e)
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if e != nil {
		return e
	}
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Message string          `json:"message"`
		Error   any             `json:"error"`
	}
	_ = json.Unmarshal(raw, &envelope)
	if res.StatusCode >= 300 {
		msg := envelope.Message
		if msg == "" && envelope.Error != nil {
			msg = fmt.Sprint(envelope.Error)
		}
		if msg == "" {
			msg = http.StatusText(res.StatusCode)
		}
		return &APIError{Status: res.StatusCode, Message: msg}
	}
	if out == nil || len(envelope.Data) == 0 {
		return nil
	}
	return json.Unmarshal(envelope.Data, out)
}

func sign(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}
