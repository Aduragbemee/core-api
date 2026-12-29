package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type MerchHandler struct {
	repo          *repository.MerchRepository
	webhookSecret string
}

func NewMerchHandler(repo *repository.MerchRepository, webhookSecret string) *MerchHandler {
	return &MerchHandler{repo: repo, webhookSecret: webhookSecret}
}

func (h *MerchHandler) ListPublicProducts(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	category := r.URL.Query().Get("category")
	items, total, err := h.repo.ListProducts(r.Context(), true, category, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *MerchHandler) GetPublicProduct(w http.ResponseWriter, r *http.Request) {
	pr, err := h.repo.GetProduct(r.Context(), chi.URLParam(r, "idOrSlug"), true)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pr, nil)
}

func (h *MerchHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey != "" {
		if status, cachedBody, hit, err := h.repo.GetIdempotencyResponse(r.Context(), idempotencyKey); err == nil && hit {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Idempotency-Replayed", "true")
			w.WriteHeader(status)
			_, _ = w.Write(cachedBody)
			return
		}
	}

	var req struct {
		CustomerEmail   string                      `json:"customer_email"`
		CustomerName    string                      `json:"customer_name"`
		ShippingAddress json.RawMessage             `json:"shipping_address"`
		ShippingCents   int64                       `json:"shipping_cents"`
		Currency        string                      `json:"currency"`
		PaymentProvider string                      `json:"payment_provider"`
		PaymentIntentID string                      `json:"payment_intent_id"`
		Items           []repository.OrderItemInput `json:"items"`
	}
	if err := decodeJSON(r, &req); err != nil || !validation.IsValidEmail(req.CustomerEmail) || req.CustomerName == "" || len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "valid customer_email, customer_name, and at least one item are required")
		return
	}
	for _, it := range req.Items {
		if it.Quantity <= 0 || it.Quantity > 50 {
			writeError(w, http.StatusBadRequest, "invalid_quantity", "Each item quantity must be between 1 and 50")
			return
		}
	}

	order := &domain.Order{
		OrderNumber:     fmt.Sprintf("ORD-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(uuid.NewString()[:6])),
		CustomerEmail:   strings.ToLower(strings.TrimSpace(req.CustomerEmail)),
		CustomerName:    strings.TrimSpace(req.CustomerName),
		ShippingAddress: req.ShippingAddress,
		ShippingCents:   req.ShippingCents,
		Currency:        req.Currency,
		PaymentProvider: req.PaymentProvider,
		PaymentIntentID: req.PaymentIntentID,
		Status:          "pending",
	}

	if err := h.repo.CreateOrderTx(r.Context(), order, req.Items); err != nil {
		handleDomainError(w, err)
		return
	}

	if idempotencyKey != "" {
		if encoded, err := json.Marshal(Envelope{Data: order}); err == nil {
			_ = h.repo.SaveIdempotencyResponse(r.Context(), idempotencyKey, r.URL.Path, http.StatusCreated, encoded, 24*time.Hour)
		}
	}

	writeJSON(w, http.StatusCreated, order, nil)
}

func (h *MerchHandler) LookupCustomerOrder(w http.ResponseWriter, r *http.Request) {
	orderNumber := chi.URLParam(r, "orderNumber")
	email := strings.TrimSpace(r.URL.Query().Get("email"))
	if orderNumber == "" || !validation.IsValidEmail(email) {
		writeError(w, http.StatusBadRequest, "invalid_request", "orderNumber and valid email query parameter are required")
		return
	}
	order, err := h.repo.LookupCustomerOrder(r.Context(), orderNumber, email)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, order, nil)
}

func (h *MerchHandler) GetOrderAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid order UUID")
		return
	}
	order, err := h.repo.GetOrderByID(r.Context(), id)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, order, nil)
}

// PaymentWebhook verifies an HMAC-SHA256 signature (X-Webhook-Signature), deduplicates by event_id, and updates order status + inventory atomically.
func (h *MerchHandler) PaymentWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "Unable to read webhook body")
		return
	}

	if h.webhookSecret != "" {
		sig := r.Header.Get("X-Webhook-Signature")
		mac := hmac.New(sha256.New, []byte(h.webhookSecret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			writeError(w, http.StatusUnauthorized, "invalid_signature", "Webhook signature verification failed")
			return
		}
	}

	var payload struct {
		EventID         string `json:"event_id"`
		Provider        string `json:"provider"`
		PaymentIntentID string `json:"payment_intent_id"`
		Event           string `json:"event"` // payment.succeeded, payment.refunded, payment.cancelled
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.PaymentIntentID == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "payment_intent_id and event are required")
		return
	}
	if payload.Provider == "" {
		payload.Provider = "stripe"
	}

	statusMap := map[string]string{
		"payment.succeeded": "paid",
		"payment.refunded":  "refunded",
		"payment.cancelled": "cancelled",
	}
	newStatus, ok := statusMap[payload.Event]
	if !ok {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"}, nil)
		return
	}

	alreadyProcessed, err := h.repo.ProcessPaymentWebhookTx(r.Context(), payload.Provider, payload.EventID, payload.Event, payload.PaymentIntentID, newStatus, body)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	if alreadyProcessed {
		writeJSON(w, http.StatusOK, map[string]string{"status": "already_processed"}, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "processed"}, nil)
}

func (h *MerchHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var pr domain.Product
	if err := decodeJSON(r, &pr); err != nil || pr.Title == "" || pr.PriceCents < 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "title and non-negative price_cents are required")
		return
	}
	if pr.Slug == "" {
		pr.Slug = slugify(pr.Title)
	}
	if pr.Category == "" {
		pr.Category = "apparel"
	}
	if err := h.repo.CreateProduct(r.Context(), &pr); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, &pr, nil)
}

func (h *MerchHandler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid product UUID")
		return
	}
	var pr domain.Product
	if err := decodeJSON(r, &pr); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	pr.ID = id
	if pr.Slug == "" {
		pr.Slug = slugify(pr.Title)
	}
	if err := h.repo.UpdateProduct(r.Context(), &pr); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, &pr, nil)
}

func (h *MerchHandler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid product UUID")
		return
	}
	if err := h.repo.DeleteProduct(r.Context(), id); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MerchHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	status := r.URL.Query().Get("status")
	items, total, err := h.repo.ListOrders(r.Context(), status, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *MerchHandler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid order UUID")
		return
	}
	var req struct {
		Status         string `json:"status"`
		TrackingNumber string `json:"tracking_number"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	updated, err := h.repo.UpdateOrderStatus(r.Context(), id, req.Status, req.TrackingNumber)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated, nil)
}
