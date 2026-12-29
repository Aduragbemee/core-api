package handler

import (
	"net/http"
	"time"

	"github.com/Aduragbemee/core-api/internal/cache"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/storage"
)

const artistProfileCacheKey = "epk:artist_profile"

type EPKHandler struct {
	repo    *repository.EPKRepository
	cache   *cache.Client
	storage *storage.S3Client
}

func NewEPKHandler(repo *repository.EPKRepository, c *cache.Client, s *storage.S3Client) *EPKHandler {
	return &EPKHandler{repo: repo, cache: c, storage: s}
}

func (h *EPKHandler) GetArtistProfile(w http.ResponseWriter, r *http.Request) {
	var cached domain.ArtistProfile
	if hit, _ := h.cache.GetJSON(r.Context(), artistProfileCacheKey, &cached); hit {
		writeJSON(w, http.StatusOK, &cached, nil)
		return
	}
	profile, err := h.repo.GetArtistProfile(r.Context())
	if err != nil {
		handleDomainError(w, err)
		return
	}
	_ = h.cache.SetJSON(r.Context(), artistProfileCacheKey, profile, 10*time.Minute)
	writeJSON(w, http.StatusOK, profile, nil)
}

func (h *EPKHandler) UpdateArtistProfile(w http.ResponseWriter, r *http.Request) {
	current, err := h.repo.GetArtistProfile(r.Context())
	if err != nil {
		handleDomainError(w, err)
		return
	}
	var updated domain.ArtistProfile
	if err := decodeJSON(r, &updated); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload")
		return
	}
	updated.ID = current.ID
	if err := h.repo.UpdateArtistProfile(r.Context(), &updated); err != nil {
		handleDomainError(w, err)
		return
	}
	_ = h.cache.Delete(r.Context(), artistProfileCacheKey)
	writeJSON(w, http.StatusOK, &updated, nil)
}

func (h *EPKHandler) ListMediaAssets(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	assetType := r.URL.Query().Get("type")
	epkOnly := r.URL.Query().Get("epk") == "true"
	items, total, err := h.repo.ListMediaAssets(r.Context(), assetType, epkOnly, p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items, domain.NewPageMeta(p, total))
}

func (h *EPKHandler) PresignMediaUpload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Folder      string `json:"folder"`
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Filename == "" || req.ContentType == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "filename and content_type are required")
		return
	}
	presigned, err := h.storage.PresignPutObject(r.Context(), req.Folder, req.Filename, req.ContentType, 15*time.Minute)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "storage_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, presigned, nil)
}

func (h *EPKHandler) CreateMediaAsset(w http.ResponseWriter, r *http.Request) {
	var m domain.MediaAsset
	if err := decodeJSON(r, &m); err != nil || m.AssetType == "" || m.Title == "" || m.URL == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "asset_type, title, and url are required")
		return
	}
	if err := h.repo.CreateMediaAsset(r.Context(), &m); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, &m, nil)
}

func (h *EPKHandler) DeleteMediaAsset(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid media asset UUID")
		return
	}
	storageKey, err := h.repo.DeleteMediaAsset(r.Context(), id)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	if storageKey != "" {
		_ = h.storage.DeleteObject(r.Context(), storageKey)
	}
	w.WriteHeader(http.StatusNoContent)
}
