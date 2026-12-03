package jaxpay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func hmacHex(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// Mirrors JaxPay's ClientAuthMiddleware: HMAC(secret, ts.METHOD.RequestURI.body).
func TestRequestSignatureMatchesJaxPay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		msg := r.Header.Get("X-Timestamp") + "." + r.Method + "." + r.URL.RequestURI() + "." + string(body)
		if r.Header.Get("X-API-Key") != "key" || !hmac.Equal([]byte(hmacHex("secret", msg)), []byte(r.Header.Get("X-Signature"))) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"error":"invalid signature"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":"p1","status":"PENDING","amount":1000}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/api/v1", APIKey: "key", APISecret: "secret", HTTP: srv.Client()}
	p, e := c.CreatePayment(context.Background(), CreatePaymentRequest{ReferenceID: "r", Method: "qris", Amount: 1000, CustomerName: "x"})
	if e != nil || p.ID != "p1" {
		t.Fatalf("create payment: %v %+v", e, p)
	}
	c.APISecret = "wrong"
	if _, e := c.GetPayment(context.Background(), "p1"); e == nil {
		t.Fatal("expected signature error")
	}
}

func TestVerifyWebhook(t *testing.T) {
	c := &Client{WebhookSecret: "whsec"}
	body := []byte(`{"event":"payment.paid"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if e := c.VerifyWebhook(ts, hmacHex("whsec", ts+"."+string(body)), body); e != nil {
		t.Fatalf("valid signature rejected: %v", e)
	}
	if e := c.VerifyWebhook(ts, hmacHex("other", ts+"."+string(body)), body); e == nil {
		t.Fatal("invalid signature accepted")
	}
	old := strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)
	if e := c.VerifyWebhook(old, hmacHex("whsec", old+"."+string(body)), body); e == nil {
		t.Fatal("stale timestamp accepted")
	}
}
