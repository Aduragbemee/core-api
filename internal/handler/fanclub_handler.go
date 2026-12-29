package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/Aduragbemee/core-api/internal/auth"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/validation"
)

type FanClubHandler struct {
	repo *repository.FanClubRepository
}

func NewFanClubHandler(repo *repository.FanClubRepository) *FanClubHandler {
	return &FanClubHandler{repo: repo}
}

func (h *FanClubHandler) Subscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string   `json:"email"`
		FullName string   `json:"full_name"`
		Country  string   `json:"country"`
		Source   string   `json:"source"`
		Tags     []string `json:"tags"`
	}
	if err := decodeJSON(r, &req); err != nil || !validation.IsValidEmail(req.Email) {
		writeError(w, http.StatusBadRequest, "invalid_request", "A valid email address is required")
		return
	}

	token, err := auth.GenerateOpaqueToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Failed to generate token")
		return
	}

	sub := &domain.Subscriber{
		Email:            strings.ToLower(strings.TrimSpace(req.Email)),
		FullName:         strings.TrimSpace(req.FullName),
		Tier:             "free",
		Source:           req.Source,
		Country:          req.Country,
		Tags:             req.Tags,
		UnsubscribeToken: token,
	}
	if err := h.repo.UpsertSubscriber(r.Context(), sub); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sub, nil)
}

func (h *FanClubHandler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "token query parameter is required")
		return
	}
	if err := h.repo.UnsubscribeByToken(r.Context(), token); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "unsubscribed"}, nil)
}

func (h *FanClubHandler) ListPublicAnnouncements(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	items, total, err := h.repo.ListAnnouncements(r.Context(), true, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *FanClubHandler) ListSubscribers(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	status := r.URL.Query().Get("status")
	tier := r.URL.Query().Get("tier")
	items, total, err := h.repo.ListSubscribers(r.Context(), status, tier, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *FanClubHandler) CreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	var a domain.Announcement
	if err := decodeJSON(r, &a); err != nil || a.Title == "" || a.Body == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "title and body are required")
		return
	}
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		a.CreatedBy = &claims.UserID
	}
	if a.PublishedAt == nil {
		now := time.Now().UTC()
		a.PublishedAt = &now
	}
	if err := h.repo.CreateAnnouncement(r.Context(), &a); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, &a, nil)
}

func (h *FanClubHandler) DeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid announcement UUID")
		return
	}
	if err := h.repo.DeleteAnnouncement(r.Context(), id); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
