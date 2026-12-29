package handler

import (
	"net/http"
	"strings"

	"github.com/Aduragbemee/core-api/internal/auth"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/validation"
)

type AnalyticsHandler struct {
	repo *repository.AnalyticsRepository
}

func NewAnalyticsHandler(repo *repository.AnalyticsRepository) *AnalyticsHandler {
	return &AnalyticsHandler{repo: repo}
}

func (h *AnalyticsHandler) TrackEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventType    string `json:"event_type"`
		ResourceType string `json:"resource_type"`
		ResourceID   string `json:"resource_id"`
		Platform     string `json:"platform"`
		Country      string `json:"country"`
		Referrer     string `json:"referrer"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	if !validation.IsOneOf(req.EventType, "release_view", "track_play", "stream_click", "ticket_click", "epk_download", "merch_view") {
		writeError(w, http.StatusBadRequest, "invalid_event_type", "Unsupported analytics event_type")
		return
	}

	ev := &domain.AnalyticsEvent{
		EventType:    req.EventType,
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceID,
		Platform:     req.Platform,
		Country:      req.Country,
		Referrer:     req.Referrer,
		IPHash:       auth.HashToken(middleware.ClientIP(r)),
	}
	if err := h.repo.RecordEvent(r.Context(), ev); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *AnalyticsHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 || len(q) > 100 {
		writeError(w, http.StatusBadRequest, "invalid_query", "Search query 'q' must be between 2 and 100 characters")
		return
	}
	results, err := h.repo.SearchPublic(r.Context(), q, 10)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, results, nil)
}

func (h *AnalyticsHandler) DashboardStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.repo.GetDashboardStats(r.Context())
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats, nil)
}
