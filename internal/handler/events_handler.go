package handler

import (
	"net/http"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/go-chi/chi/v5"
)

type EventsHandler struct {
	repo *repository.EventsRepository
}

func NewEventsHandler(repo *repository.EventsRepository) *EventsHandler {
	return &EventsHandler{repo: repo}
}

func (h *EventsHandler) ListPublicEvents(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	status := r.URL.Query().Get("status")
	items, total, err := h.repo.ListEvents(r.Context(), true, status, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *EventsHandler) GetPublicEvent(w http.ResponseWriter, r *http.Request) {
	ev, err := h.repo.GetEvent(r.Context(), chi.URLParam(r, "idOrSlug"), true)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev, nil)
}

func (h *EventsHandler) ListAdminEvents(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	status := r.URL.Query().Get("status")
	items, total, err := h.repo.ListEvents(r.Context(), false, status, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *EventsHandler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	var ev domain.Event
	if err := decodeJSON(r, &ev); err != nil || ev.Title == "" || ev.VenueName == "" || ev.City == "" || ev.Country == "" || ev.EventDate.IsZero() {
		writeError(w, http.StatusBadRequest, "invalid_request", "title, venue_name, city, country, and event_date are required")
		return
	}
	if ev.Slug == "" {
		ev.Slug = slugify(ev.Title + "-" + ev.City)
	}
	if err := h.repo.CreateEvent(r.Context(), &ev); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, &ev, nil)
}

func (h *EventsHandler) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid event UUID")
		return
	}
	var ev domain.Event
	if err := decodeJSON(r, &ev); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	ev.ID = id
	if ev.Slug == "" {
		ev.Slug = slugify(ev.Title + "-" + ev.City)
	}
	if err := h.repo.UpdateEvent(r.Context(), &ev); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, &ev, nil)
}

func (h *EventsHandler) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid event UUID")
		return
	}
	if err := h.repo.DeleteEvent(r.Context(), id); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
