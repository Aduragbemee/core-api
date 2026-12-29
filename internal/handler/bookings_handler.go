package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/service"
	"github.com/Aduragbemee/core-api/internal/validation"
	"github.com/google/uuid"
)

type BookingsHandler struct {
	repo *repository.BookingsRepository
	auth *service.AuthService
}

func NewBookingsHandler(repo *repository.BookingsRepository, authSvc *service.AuthService) *BookingsHandler {
	return &BookingsHandler{repo: repo, auth: authSvc}
}

func (h *BookingsHandler) SubmitInquiry(w http.ResponseWriter, r *http.Request) {
	var b domain.Booking
	if err := decodeJSON(r, &b); err != nil || b.FullName == "" || !validation.IsValidEmail(b.Email) || b.Message == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "full_name, valid email, and message are required")
		return
	}
	if b.InquiryType == "" {
		b.InquiryType = "booking"
	}
	b.ReferenceCode = fmt.Sprintf("ADU-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(uuid.NewString()[:6]))
	b.Status = "new"

	if err := h.repo.CreateBooking(r.Context(), &b); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, &b, nil)
}

func (h *BookingsHandler) ListBookings(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	status := r.URL.Query().Get("status")
	inquiryType := r.URL.Query().Get("type")
	items, total, err := h.repo.ListBookings(r.Context(), status, inquiryType, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *BookingsHandler) GetBooking(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid booking UUID")
		return
	}
	b, err := h.repo.GetBooking(r.Context(), id)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b, nil)
}

func (h *BookingsHandler) UpdateBookingWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid booking UUID")
		return
	}
	var req struct {
		Status        string     `json:"status"`
		InternalNotes string     `json:"internal_notes"`
		AssignedTo    *uuid.UUID `json:"assigned_to"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	updated, err := h.repo.UpdateBookingWorkflow(r.Context(), id, req.Status, req.InternalNotes, req.AssignedTo)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		h.auth.Audit(r.Context(), &claims.UserID, claims.Email, "update_workflow", "booking", id.String(), middleware.ClientIP(r), req)
	}
	writeJSON(w, http.StatusOK, updated, nil)
}
