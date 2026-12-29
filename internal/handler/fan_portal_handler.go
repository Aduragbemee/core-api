package handler

import (
	"net/http"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/mailer"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/service"
	"github.com/Aduragbemee/core-api/internal/validation"
)

type FanPortalHandler struct {
	repo      *repository.FanPortalRepository
	authSvc   *service.AuthService
	emailRepo *repository.EmailQueueRepository
}

func NewFanPortalHandler(repo *repository.FanPortalRepository, authSvc *service.AuthService, emailRepo *repository.EmailQueueRepository) *FanPortalHandler {
	return &FanPortalHandler{repo: repo, authSvc: authSvc, emailRepo: emailRepo}
}

// Register creates a new fan account, returns JWT tokens, and enqueues a welcome email.
func (h *FanPortalHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		FullName string `json:"full_name"`
	}
	if err := decodeJSON(r, &req); err != nil || !validation.IsValidEmail(req.Email) || req.FullName == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "valid email, full_name, and password are required")
		return
	}
	if err := validation.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}

	u, err := h.authSvc.CreateUser(r.Context(), req.Email, req.Password, req.FullName, domain.RoleFan)
	if err != nil {
		handleDomainError(w, err)
		return
	}

	if h.emailRepo != nil {
		_ = h.emailRepo.Enqueue(r.Context(), u.Email, u.FullName, "Welcome to AduragbemeeSings!", mailer.FanWelcomeHTML(u.FullName), "fan_welcome")
	}

	tokens, err := h.authSvc.Login(r.Context(), req.Email, req.Password, r.UserAgent(), middleware.ClientIP(r))
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, tokens, nil)
}

func (h *FanPortalHandler) ListSavedReleases(w http.ResponseWriter, r *http.Request) {
	claims, _ := middleware.ClaimsFromContext(r.Context())
	p := parsePageParams(r)
	items, total, err := h.repo.ListSavedReleases(r.Context(), claims.UserID, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *FanPortalHandler) SaveRelease(w http.ResponseWriter, r *http.Request) {
	claims, _ := middleware.ClaimsFromContext(r.Context())
	releaseID, err := parseUUIDParam(r, "releaseId")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid release UUID")
		return
	}
	if err := h.repo.SaveRelease(r.Context(), claims.UserID, releaseID); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "saved"}, nil)
}

func (h *FanPortalHandler) UnsaveRelease(w http.ResponseWriter, r *http.Request) {
	claims, _ := middleware.ClaimsFromContext(r.Context())
	releaseID, err := parseUUIDParam(r, "releaseId")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid release UUID")
		return
	}
	if err := h.repo.UnsaveRelease(r.Context(), claims.UserID, releaseID); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *FanPortalHandler) ListMyOrders(w http.ResponseWriter, r *http.Request) {
	claims, _ := middleware.ClaimsFromContext(r.Context())
	p := parsePageParams(r)
	items, total, err := h.repo.ListOrdersByEmail(r.Context(), claims.Email, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *FanPortalHandler) GetMyMembership(w http.ResponseWriter, r *http.Request) {
	claims, _ := middleware.ClaimsFromContext(r.Context())
	m, err := h.repo.GetOrCreateMembership(r.Context(), claims.UserID)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m, nil)
}

func (h *FanPortalHandler) ListExclusives(w http.ResponseWriter, r *http.Request) {
	claims, _ := middleware.ClaimsFromContext(r.Context())
	m, err := h.repo.GetOrCreateMembership(r.Context(), claims.UserID)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	if m.Status != "active" || m.Tier == "free" {
		writeError(w, http.StatusForbidden, "vip_required", "Active VIP or Inner Circle membership is required to access exclusives")
		return
	}
	p := parsePageParams(r)
	items, total, err := h.repo.ListExclusiveAnnouncements(r.Context(), m.Tier, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}
