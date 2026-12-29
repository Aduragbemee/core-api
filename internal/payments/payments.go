package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type CheckoutRequest struct {
	OrderNumber   string
	CustomerEmail string
	AmountCents   int64
	Currency      string
	SuccessURL    string
	CancelURL     string
	Description   string
}

type CheckoutSession struct {
	Provider        string `json:"provider"`
	PaymentIntentID string `json:"payment_intent_id"`
	CheckoutURL     string `json:"checkout_url"`
}

type Gateway struct {
	stripeKey   string
	paystackKey string
	httpClient  *http.Client
}

func NewGateway(stripeKey, paystackKey string) *Gateway {
	return &Gateway{
		stripeKey:   strings.TrimSpace(stripeKey),
		paystackKey: strings.TrimSpace(paystackKey),
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (g *Gateway) CreateCheckout(ctx context.Context, provider string, req CheckoutRequest) (*CheckoutSession, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "stripe":
		return g.createStripeSession(ctx, req)
	case "paystack":
		return g.createPaystackSession(ctx, req)
	default:
		return nil, fmt.Errorf("unsupported payment provider: %s", provider)
	}
}

func (g *Gateway) createStripeSession(ctx context.Context, req CheckoutRequest) (*CheckoutSession, error) {
	if g.stripeKey == "" {
		return nil, fmt.Errorf("STRIPE_SECRET_KEY is not configured")
	}
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("customer_email", req.CustomerEmail)
	form.Set("client_reference_id", req.OrderNumber)
	form.Set("success_url", req.SuccessURL)
	form.Set("cancel_url", req.CancelURL)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(req.Currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(req.AmountCents, 10))
	form.Set("line_items[0][price_data][product_data][name]", req.Description)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+g.stripeKey)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("stripe request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("stripe error (%d): %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return &CheckoutSession{
		Provider:        "stripe",
		PaymentIntentID: parsed.ID,
		CheckoutURL:     parsed.URL,
	}, nil
}

func (g *Gateway) createPaystackSession(ctx context.Context, req CheckoutRequest) (*CheckoutSession, error) {
	if g.paystackKey == "" {
		return nil, fmt.Errorf("PAYSTACK_SECRET_KEY is not configured")
	}
	payload := map[string]any{
		"email":        req.CustomerEmail,
		"amount":       req.AmountCents, // Paystack uses lowest currency unit (kobo/cents)
		"currency":     strings.ToUpper(req.Currency),
		"reference":    req.OrderNumber,
		"callback_url": req.SuccessURL,
	}
	raw, _ := json.Marshal(payload)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.paystack.co/transaction/initialize", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+g.paystackKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("paystack request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("paystack error (%d): %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Status bool `json:"status"`
		Data   struct {
			AuthorizationURL string `json:"authorization_url"`
			Reference        string `json:"reference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return &CheckoutSession{
		Provider:        "paystack",
		PaymentIntentID: parsed.Data.Reference,
		CheckoutURL:     parsed.Data.AuthorizationURL,
	}, nil
}
