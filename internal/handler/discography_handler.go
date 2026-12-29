package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Aduragbemee/core-api/internal/cache"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/service"
	"github.com/go-chi/chi/v5"
)

type DiscographyHandler struct {
	repo  *repository.DiscographyRepository
	cache *cache.Client
	auth  *service.AuthService
}

func NewDiscographyHandler(repo *repository.DiscographyRepository, c *cache.Client, authSvc *service.AuthService) *DiscographyHandler {
	return &DiscographyHandler{repo: repo, cache: c, auth: authSvc}
}

func (h *DiscographyHandler) ListPublicReleases(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	relType := r.URL.Query().Get("type")
	items, total, err := h.repo.ListReleases(r.Context(), true, relType, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *DiscographyHandler) GetPublicRelease(w http.ResponseWriter, r *http.Request) {
	idOrSlug := chi.URLParam(r, "idOrSlug")
	cacheKey := fmt.Sprintf("release:public:%s", idOrSlug)

	var cached domain.Release
	if hit, _ := h.cache.GetJSON(r.Context(), cacheKey, &cached); hit {
		writeJSON(w, http.StatusOK, &cached, nil)
		return
	}

	rel, err := h.repo.GetReleaseBySlugOrID(r.Context(), idOrSlug, true)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	_ = h.cache.SetJSON(r.Context(), cacheKey, rel, 5*time.Minute)
	writeJSON(w, http.StatusOK, rel, nil)
}

func (h *DiscographyHandler) ListAdminReleases(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	relType := r.URL.Query().Get("type")
	items, total, err := h.repo.ListReleases(r.Context(), false, relType, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *DiscographyHandler) CreateRelease(w http.ResponseWriter, r *http.Request) {
	var rel domain.Release
	if err := decodeJSON(r, &rel); err != nil || rel.Title == "" || rel.ReleaseType == "" || rel.ReleaseDate == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "title, release_type, and release_date (YYYY-MM-DD) are required")
		return
	}
	if rel.Slug == "" {
		rel.Slug = slugify(rel.Title)
	}
	if err := h.repo.CreateRelease(r.Context(), &rel); err != nil {
		handleDomainError(w, err)
		return
	}
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		h.auth.Audit(r.Context(), &claims.UserID, claims.Email, "create", "release", rel.ID.String(), middleware.ClientIP(r), map[string]string{"title": rel.Title})
	}
	writeJSON(w, http.StatusCreated, &rel, nil)
}

func (h *DiscographyHandler) UpdateRelease(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid release UUID")
		return
	}
	var rel domain.Release
	if err := decodeJSON(r, &rel); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	rel.ID = id
	if rel.Slug == "" {
		rel.Slug = slugify(rel.Title)
	}
	if err := h.repo.UpdateRelease(r.Context(), &rel); err != nil {
		handleDomainError(w, err)
		return
	}
	_ = h.cache.Delete(r.Context(), fmt.Sprintf("release:public:%s", rel.Slug), fmt.Sprintf("release:public:%s", rel.ID.String()))
	writeJSON(w, http.StatusOK, &rel, nil)
}

func (h *DiscographyHandler) DeleteRelease(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid release UUID")
		return
	}
	if err := h.repo.DeleteRelease(r.Context(), id); err != nil {
		handleDomainError(w, err)
		return
	}
	_ = h.cache.Delete(r.Context(), fmt.Sprintf("release:public:%s", id.String()))
	w.WriteHeader(http.StatusNoContent)
}

func (h *DiscographyHandler) AddTrack(w http.ResponseWriter, r *http.Request) {
	releaseID, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid release UUID")
		return
	}
	var track domain.Track
	if err := decodeJSON(r, &track); err != nil || track.Title == "" || track.TrackNumber <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "title and positive track_number are required")
		return
	}
	track.ReleaseID = releaseID
	if err := h.repo.AddTrack(r.Context(), &track); err != nil {
		handleDomainError(w, err)
		return
	}
	_ = h.cache.Delete(r.Context(), fmt.Sprintf("release:public:%s", releaseID.String()))
	writeJSON(w, http.StatusCreated, &track, nil)
}

func (h *DiscographyHandler) DeleteTrack(w http.ResponseWriter, r *http.Request) {
	trackID, err := parseUUIDParam(r, "trackId")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid track UUID")
		return
	}
	if err := h.repo.DeleteTrack(r.Context(), trackID); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
