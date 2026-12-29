package handler

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Aduragbemee/core-api/internal/auth"
	"github.com/Aduragbemee/core-api/internal/cache"
	"github.com/Aduragbemee/core-api/internal/config"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/payments"
	"github.com/google/uuid"
)

func newTestRouter() (http.Handler, *auth.TokenManager) {
	cfg := &config.Config{
		AppName:            "test-api",
		CORSAllowedOrigins: []string{"http://localhost:3000"},
		RateLimitRPS:       1000,
		RateLimitWindow:    time.Minute,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!!", 15*time.Minute, 24*time.Hour, "test")

	r := NewRouter(RouterDeps{
		Config:       cfg,
		Logger:       logger,
		Cache:        &cache.Client{},
		Tokens:       tm,
		Auth:         NewAuthHandler(nil),
		Discography:  NewDiscographyHandler(nil, &cache.Client{}, nil),
		Events:       NewEventsHandler(nil),
		Bookings:     NewBookingsHandler(nil, nil),
		FanClub:      NewFanClubHandler(nil),
		Merch:        NewMerchHandler(nil, "whsec_test_secret"),
		EPK:          NewEPKHandler(nil, &cache.Client{}, nil),
		Analytics:    NewAnalyticsHandler(nil),
		FanPortal:    NewFanPortalHandler(nil, nil, nil),
		Integrations: NewIntegrationsHandler(payments.NewGateway("", ""), nil, "", nil, nil, nil),
	})
	return r, tm
}

func TestRouter_HealthAndSecurityHeaders(t *testing.T) {
	r, _ := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("missing X-Frame-Options DENY header")
	}
	if rec.Header().Get("traceparent") == "" {
		t.Errorf("expected traceparent header to be propagated")
	}
}

func TestRouter_AuthAndRBACEnforcement(t *testing.T) {
	r, tm := newTestRouter()

	// 1. Unauthenticated access to protected routes -> 401
	for _, path := range []string{"/api/v1/auth/me", "/api/v1/fan/exclusives", "/api/v1/admin/dashboard/stats"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without token: expected 401, got %d", path, rec.Code)
		}
	}

	// 2. Fan role attempting admin route -> 403
	fanToken, _, err := tm.GenerateAccessToken(&domain.User{
		ID:    uuid.New(),
		Email: "fan@example.com",
		Role:  domain.RoleFan,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard/stats", nil)
	req.Header.Set("Authorization", "Bearer "+fanToken)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("fan accessing admin dashboard: expected 403, got %d", rec.Code)
	}
}

func TestRouter_WebhookSignatureAndValidation(t *testing.T) {
	r, _ := newTestRouter()

	// 1. Invalid HMAC signature -> 401
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments", bytes.NewBufferString(`{"payment_intent_id":"pi_1","event":"payment.succeeded"}`))
	req.Header.Set("X-Webhook-Signature", "invalid_sig")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("invalid webhook signature: expected 401, got %d", rec.Code)
	}

	// 2. Unsafe javascript: URL in checkout -> 400
	badCheckout := `{"provider":"stripe","order_number":"ORD-1","customer_email":"a@b.com","amount_cents":1000,"success_url":"javascript:alert(1)","cancel_url":"https://ok.com"}`
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/merch/checkout", bytes.NewBufferString(badCheckout))
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Errorf("unsafe checkout URL: expected 400, got %d", rec2.Code)
	}

	// 3. Short search query -> 400
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=a", nil)
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest {
		t.Errorf("short search query: expected 400, got %d", rec3.Code)
	}
}
