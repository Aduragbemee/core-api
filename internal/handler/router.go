package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Aduragbemee/core-api/docs"
	"github.com/Aduragbemee/core-api/internal/auth"
	"github.com/Aduragbemee/core-api/internal/cache"
	"github.com/Aduragbemee/core-api/internal/config"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RouterDeps struct {
	Config      *config.Config
	Logger      *slog.Logger
	DB          *pgxpool.Pool
	Cache       *cache.Client
	Tokens      *auth.TokenManager
	Auth        *AuthHandler
	Discography *DiscographyHandler
	Events      *EventsHandler
	Bookings    *BookingsHandler
	FanClub     *FanClubHandler
	Merch       *MerchHandler
	EPK         *EPKHandler
}

func NewRouter(d RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(30 * time.Second))
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.StructuredLogger(d.Logger))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   d.Config.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID", "X-Webhook-Signature"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(middleware.RateLimit(d.Cache, d.Config.RateLimitRPS, d.Config.RateLimitWindow))

	// Health & Readiness Probes
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": d.Config.AppName,
		}, nil)
	})

	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		dbStatus := "ok"
		if err := d.DB.Ping(ctx); err != nil {
			dbStatus = "error"
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": dbStatus}, nil)
			return
		}
		redisStatus := "ok"
		if err := d.Cache.Ping(ctx); err != nil {
			redisStatus = "degraded"
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":   "ready",
			"database": dbStatus,
			"redis":    redisStatus,
		}, nil)
	})

	// OpenAPI 3.0 Spec & Interactive Swagger UI
	r.Get("/docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(docs.OpenAPISpec)
	})
	r.Get("/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(swaggerUIHTML))
	})

	// API v1
	r.Route("/api/v1", func(v1 chi.Router) {
		// Auth
		v1.Route("/auth", func(ar chi.Router) {
			ar.Post("/login", d.Auth.Login)
			ar.Post("/refresh", d.Auth.Refresh)
			ar.Post("/logout", d.Auth.Logout)
			ar.With(middleware.RequireAuth(d.Tokens)).Get("/me", d.Auth.Me)
		})

		// Public Discography
		v1.Get("/releases", d.Discography.ListPublicReleases)
		v1.Get("/releases/{idOrSlug}", d.Discography.GetPublicRelease)

		// Public Events & Tour Dates
		v1.Get("/events", d.Events.ListPublicEvents)
		v1.Get("/events/{idOrSlug}", d.Events.GetPublicEvent)

		// Public Bookings & Management Inquiries
		v1.Post("/bookings", d.Bookings.SubmitInquiry)

		// Public Fan Club & Newsletter
		v1.Post("/fanclub/subscribe", d.FanClub.Subscribe)
		v1.Post("/fanclub/unsubscribe", d.FanClub.Unsubscribe)
		v1.Get("/fanclub/announcements", d.FanClub.ListPublicAnnouncements)

		// Public Merch Store & Checkout
		v1.Get("/merch/products", d.Merch.ListPublicProducts)
		v1.Get("/merch/products/{idOrSlug}", d.Merch.GetPublicProduct)
		v1.Post("/merch/orders", d.Merch.CreateOrder)
		v1.Post("/webhooks/payments", d.Merch.PaymentWebhook)

		// Public EPK & Media Gallery
		v1.Get("/epk/profile", d.EPK.GetArtistProfile)
		v1.Get("/epk/media", d.EPK.ListMediaAssets)

		// Protected Admin & Management CMS Routes
		v1.Route("/admin", func(adm chi.Router) {
			adm.Use(middleware.RequireAuth(d.Tokens))
			adm.Use(middleware.RequireRoles(domain.RoleAdmin, domain.RoleManager, domain.RoleEditor))

			// Discography CMS
			adm.Get("/releases", d.Discography.ListAdminReleases)
			adm.Post("/releases", d.Discography.CreateRelease)
			adm.Put("/releases/{id}", d.Discography.UpdateRelease)
			adm.Delete("/releases/{id}", d.Discography.DeleteRelease)
			adm.Post("/releases/{id}/tracks", d.Discography.AddTrack)
			adm.Delete("/tracks/{trackId}", d.Discography.DeleteTrack)

			// Events CMS
			adm.Get("/events", d.Events.ListAdminEvents)
			adm.Post("/events", d.Events.CreateEvent)
			adm.Put("/events/{id}", d.Events.UpdateEvent)
			adm.Delete("/events/{id}", d.Events.DeleteEvent)

			// Bookings Workflow
			adm.Get("/bookings", d.Bookings.ListBookings)
			adm.Get("/bookings/{id}", d.Bookings.GetBooking)
			adm.Patch("/bookings/{id}", d.Bookings.UpdateBookingWorkflow)

			// Fan Club Management
			adm.Get("/fanclub/subscribers", d.FanClub.ListSubscribers)
			adm.Post("/fanclub/announcements", d.FanClub.CreateAnnouncement)
			adm.Delete("/fanclub/announcements/{id}", d.FanClub.DeleteAnnouncement)

			// Merch Store & Orders Management
			adm.Post("/merch/products", d.Merch.CreateProduct)
			adm.Put("/merch/products/{id}", d.Merch.UpdateProduct)
			adm.Delete("/merch/products/{id}", d.Merch.DeleteProduct)
			adm.Get("/merch/orders", d.Merch.ListOrders)
			adm.Patch("/merch/orders/{id}", d.Merch.UpdateOrderStatus)

			// EPK & Media Uploads
			adm.Put("/epk/profile", d.EPK.UpdateArtistProfile)
			adm.Post("/epk/media/presign", d.EPK.PresignMediaUpload)
			adm.Post("/epk/media", d.EPK.CreateMediaAsset)
			adm.Delete("/epk/media/{id}", d.EPK.DeleteMediaAsset)

			// Audit Logs (Admin & Manager only)
			adm.With(middleware.RequireRoles(domain.RoleAdmin, domain.RoleManager)).Get("/audit-logs", d.Auth.ListAuditLogs)
		})
	})

	return r
}

const swaggerUIHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <title>AduragbemeeSings Core API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = () => {
      SwaggerUIBundle({ url: '/docs/openapi.yaml', dom_id: '#swagger-ui' });
    };
  </script>
</body>
</html>`
