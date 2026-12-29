package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/integrations/spotify"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/payments"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/service"
	"github.com/Aduragbemee/core-api/internal/validation"
)

type IntegrationsHandler struct {
	payments    *payments.Gateway
	spotify     *spotify.Client
	spotifyID   string
	discography *repository.DiscographyRepository
	emailRepo   *repository.EmailQueueRepository
	authSvc     *service.AuthService
}

func NewIntegrationsHandler(
	gw *payments.Gateway,
	sp *spotify.Client,
	spotifyArtistID string,
	discog *repository.DiscographyRepository,
	emailRepo *repository.EmailQueueRepository,
	authSvc *service.AuthService,
) *IntegrationsHandler {
	return &IntegrationsHandler{
		payments:    gw,
		spotify:     sp,
		spotifyID:   spotifyArtistID,
		discography: discog,
		emailRepo:   emailRepo,
		authSvc:     authSvc,
	}
}

// CreateCheckoutSession creates a live Stripe or Paystack checkout URL.
func (h *IntegrationsHandler) CreateCheckoutSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider      string `json:"provider"` // stripe | paystack
		OrderNumber   string `json:"order_number"`
		CustomerEmail string `json:"customer_email"`
		AmountCents   int64  `json:"amount_cents"`
		Currency      string `json:"currency"`
		SuccessURL    string `json:"success_url"`
		CancelURL     string `json:"cancel_url"`
		Description   string `json:"description"`
	}
	if err := decodeJSON(r, &req); err != nil || !validation.IsValidEmail(req.CustomerEmail) || req.AmountCents <= 0 || req.OrderNumber == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "provider, order_number, valid customer_email, and positive amount_cents are required")
		return
	}
	if !validation.IsSafeURL(req.SuccessURL) || !validation.IsSafeURL(req.CancelURL) {
		writeError(w, http.StatusBadRequest, "invalid_url", "success_url and cancel_url must be valid http(s) URLs")
		return
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	if req.Description == "" {
		req.Description = "AduragbemeeSings Official Merch Order " + req.OrderNumber
	}

	session, err := h.payments.CreateCheckout(r.Context(), req.Provider, payments.CheckoutRequest{
		OrderNumber:   req.OrderNumber,
		CustomerEmail: req.CustomerEmail,
		AmountCents:   req.AmountCents,
		Currency:      req.Currency,
		SuccessURL:    req.SuccessURL,
		CancelURL:     req.CancelURL,
		Description:   req.Description,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "payment_provider_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, session, nil)
}

// SyncSpotifyCatalog imports albums and tracks from Spotify Web API into PostgreSQL.
func (h *IntegrationsHandler) SyncSpotifyCatalog(w http.ResponseWriter, r *http.Request) {
	if h.spotify == nil || !h.spotify.IsConfigured() {
		writeError(w, http.StatusServiceUnavailable, "spotify_not_configured", "SPOTIFY_CLIENT_ID and SPOTIFY_CLIENT_SECRET must be configured")
		return
	}
	artistID := strings.TrimSpace(r.URL.Query().Get("artist_id"))
	if artistID == "" {
		artistID = h.spotifyID
	}
	if artistID == "" {
		writeError(w, http.StatusBadRequest, "missing_artist_id", "Provide artist_id query param or configure SPOTIFY_ARTIST_ID")
		return
	}

	albums, err := h.spotify.FetchArtistAlbums(r.Context(), artistID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "spotify_error", err.Error())
		return
	}

	importedReleases := 0
	importedTracks := 0
	for _, alb := range albums {
		cover := ""
		if len(alb.Images) > 0 {
			cover = alb.Images[0].URL
		}
		relDate := alb.ReleaseDate
		if len(relDate) == 4 {
			relDate += "-01-01"
		} else if len(relDate) == 7 {
			relDate += "-01"
		}
		links, _ := json.Marshal(map[string]string{"spotify": alb.ExternalURLs.Spotify})
		rel := &domain.Release{
			Slug:           slugify(alb.Name),
			Title:          alb.Name,
			ReleaseType:    normalizeReleaseType(alb.AlbumType),
			ReleaseDate:    relDate,
			CoverArtURL:    cover,
			StreamingLinks: links,
			IsPublished:    true,
		}
		if err := h.discography.CreateRelease(r.Context(), rel); err != nil {
			continue // skip duplicates
		}
		importedReleases++

		tracks, err := h.spotify.FetchAlbumTracks(r.Context(), alb.ID)
		if err != nil {
			continue
		}
		for _, tr := range tracks {
			tLinks, _ := json.Marshal(map[string]string{"spotify": tr.ExternalURLs.Spotify})
			err := h.discography.AddTrack(r.Context(), &domain.Track{
				ReleaseID:       rel.ID,
				TrackNumber:     tr.TrackNumber,
				Title:           tr.Name,
				DurationSeconds: tr.DurationMs / 1000,
				Explicit:        tr.Explicit,
				PreviewAudioURL: tr.PreviewURL,
				StreamingLinks:  tLinks,
			})
			if err == nil {
				importedTracks++
			}
		}
	}

	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		h.authSvc.Audit(r.Context(), &claims.UserID, claims.Email, "spotify_sync", "discography", artistID, middleware.ClientIP(r), map[string]int{
			"imported_releases": importedReleases,
			"imported_tracks":   importedTracks,
		})
	}

	writeJSON(w, http.StatusOK, map[string]int{
		"albums_scanned":    len(albums),
		"imported_releases": importedReleases,
		"imported_tracks":   importedTracks,
	}, nil)
}

// BroadcastCampaign enqueues a newsletter/campaign email to all active subscribers in a tier.
func (h *IntegrationsHandler) BroadcastCampaign(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AudienceTier string `json:"audience_tier"` // all | free | vip | inner_circle
		Subject      string `json:"subject"`
		HTMLBody     string `json:"html_body"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.HTMLBody) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "subject and html_body are required")
		return
	}
	if req.AudienceTier == "" {
		req.AudienceTier = "all"
	}
	if !validation.IsOneOf(req.AudienceTier, "all", "free", "vip", "inner_circle") {
		writeError(w, http.StatusBadRequest, "invalid_tier", "audience_tier must be one of: all, free, vip, inner_circle")
		return
	}

	count, err := h.emailRepo.EnqueueBroadcast(r.Context(), req.AudienceTier, req.Subject, req.HTMLBody)
	if err != nil {
		handleDomainError(w, err)
		return
	}

	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		h.authSvc.Audit(r.Context(), &claims.UserID, claims.Email, "campaign_broadcast", "email_jobs", req.AudienceTier, middleware.ClientIP(r), map[string]any{
			"subject":  req.Subject,
			"enqueued": count,
		})
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":         "enqueued",
		"audience_tier":  req.AudienceTier,
		"emails_queued":  count,
	}, nil)
}

func normalizeReleaseType(spotifyType string) string {
	switch strings.ToLower(spotifyType) {
	case "album", "single", "compilation":
		return strings.ToLower(spotifyType)
	default:
		return "single"
	}
}
