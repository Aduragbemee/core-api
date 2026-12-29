package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AnalyticsRepository struct {
	pool *pgxpool.Pool
}

func NewAnalyticsRepository(pool *pgxpool.Pool) *AnalyticsRepository {
	return &AnalyticsRepository{pool: pool}
}

func (r *AnalyticsRepository) RecordEvent(ctx context.Context, ev *domain.AnalyticsEvent) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO analytics_events (event_type, resource_type, resource_id, platform, country, referrer, ip_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, ev.EventType, ev.ResourceType, ev.ResourceID, ev.Platform, ev.Country, ev.Referrer, ev.IPHash)
	return mapPGError(err)
}

func (r *AnalyticsRepository) GetDashboardStats(ctx context.Context) (*domain.DashboardStats, error) {
	stats := &domain.DashboardStats{
		EventsLast30Days: make(map[string]int64),
	}

	err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM releases WHERE is_published = TRUE),
			(SELECT COUNT(*) FROM events WHERE is_published = TRUE AND status = 'upcoming' AND event_date >= NOW()),
			(SELECT COUNT(*) FROM bookings WHERE status = 'new'),
			(SELECT COUNT(*) FROM subscribers WHERE status = 'active'),
			(SELECT COUNT(*) FROM orders WHERE status IN ('paid', 'processing', 'shipped', 'delivered')),
			(SELECT COALESCE(SUM(total_cents), 0) FROM orders WHERE status IN ('paid', 'processing', 'shipped', 'delivered'))
	`).Scan(
		&stats.PublishedReleases,
		&stats.UpcomingEvents,
		&stats.NewBookings,
		&stats.ActiveSubscribers,
		&stats.PaidOrdersCount,
		&stats.TotalRevenueCents,
	)
	if err != nil {
		return nil, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT event_type, COUNT(*)
		FROM analytics_events
		WHERE created_at >= NOW() - INTERVAL '30 days'
		GROUP BY event_type
	`)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var et string
		var cnt int64
		if err := rows.Scan(&et, &cnt); err != nil {
			return nil, err
		}
		stats.EventsLast30Days[et] = cnt
	}
	return stats, nil
}

type SearchResults struct {
	Releases []SearchHit `json:"releases"`
	Events   []SearchHit `json:"events"`
	Products []SearchHit `json:"products"`
}

type SearchHit struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	ImageURL string `json:"image_url"`
}

func (r *AnalyticsRepository) SearchPublic(ctx context.Context, query string, limit int) (*SearchResults, error) {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	pattern := "%" + query + "%"
	res := &SearchResults{
		Releases: make([]SearchHit, 0),
		Events:   make([]SearchHit, 0),
		Products: make([]SearchHit, 0),
	}

	relRows, err := r.pool.Query(ctx, `
		SELECT id::text, slug, title, release_type, cover_art_url
		FROM releases
		WHERE is_published = TRUE AND (title ILIKE $1 OR description ILIKE $1)
		ORDER BY release_date DESC
		LIMIT $2
	`, pattern, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	for relRows.Next() {
		var h SearchHit
		if err := relRows.Scan(&h.ID, &h.Slug, &h.Title, &h.Subtitle, &h.ImageURL); err == nil {
			res.Releases = append(res.Releases, h)
		}
	}
	relRows.Close()

	evRows, err := r.pool.Query(ctx, `
		SELECT id::text, slug, title, venue_name || ', ' || city, poster_url
		FROM events
		WHERE is_published = TRUE AND (title ILIKE $1 OR city ILIKE $1 OR venue_name ILIKE $1)
		ORDER BY event_date ASC
		LIMIT $2
	`, pattern, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	for evRows.Next() {
		var h SearchHit
		if err := evRows.Scan(&h.ID, &h.Slug, &h.Title, &h.Subtitle, &h.ImageURL); err == nil {
			res.Events = append(res.Events, h)
		}
	}
	evRows.Close()

	prodRows, err := r.pool.Query(ctx, `
		SELECT id::text, slug, title, category, COALESCE(images->>0, '')
		FROM products
		WHERE is_active = TRUE AND (title ILIKE $1 OR description ILIKE $1)
		ORDER BY is_featured DESC, created_at DESC
		LIMIT $2
	`, pattern, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	for prodRows.Next() {
		var h SearchHit
		if err := prodRows.Scan(&h.ID, &h.Slug, &h.Title, &h.Subtitle, &h.ImageURL); err == nil {
			res.Products = append(res.Products, h)
		}
	}
	prodRows.Close()

	return res, nil
}

func (r *AnalyticsRepository) MarkPastEventsCompleted(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE events
		SET status = 'completed'
		WHERE status = 'upcoming' AND event_date < NOW() - INTERVAL '6 hours'
	`)
	if err != nil {
		return 0, mapPGError(err)
	}
	return tag.RowsAffected(), nil
}
