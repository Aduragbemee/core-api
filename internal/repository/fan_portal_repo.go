package repository

import (
	"context"
	"time"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FanMembership struct {
	ID                     uuid.UUID  `json:"id"`
	UserID                 uuid.UUID  `json:"user_id"`
	Tier                   string     `json:"tier"`
	Status                 string     `json:"status"`
	Provider               string     `json:"provider"`
	ProviderSubscriptionID string     `json:"provider_subscription_id"`
	CurrentPeriodEnd       *time.Time `json:"current_period_end,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

type FanPortalRepository struct {
	pool *pgxpool.Pool
}

func NewFanPortalRepository(pool *pgxpool.Pool) *FanPortalRepository {
	return &FanPortalRepository{pool: pool}
}

func (r *FanPortalRepository) SaveRelease(ctx context.Context, userID, releaseID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO fan_saved_releases (user_id, release_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id, release_id) DO NOTHING
	`, userID, releaseID)
	return mapPGError(err)
}

func (r *FanPortalRepository) UnsaveRelease(ctx context.Context, userID, releaseID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM fan_saved_releases WHERE user_id = $1 AND release_id = $2
	`, userID, releaseID)
	return mapPGError(err)
}

func (r *FanPortalRepository) ListSavedReleases(ctx context.Context, userID uuid.UUID, p domain.PageParams) ([]domain.Release, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM fan_saved_releases WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT rel.id, rel.slug, rel.title, rel.release_type, TO_CHAR(rel.release_date, 'YYYY-MM-DD'),
		       rel.cover_art_url, rel.description, rel.record_label, rel.upc, rel.streaming_links,
		       rel.credits, rel.is_featured, rel.is_published, rel.created_at, rel.updated_at
		FROM fan_saved_releases fsr
		JOIN releases rel ON rel.id = fsr.release_id
		WHERE fsr.user_id = $1 AND rel.is_published = TRUE
		ORDER BY fsr.created_at DESC
		LIMIT $2 OFFSET $3
	`, userID, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Release, 0)
	for rows.Next() {
		var rel domain.Release
		if err := rows.Scan(
			&rel.ID, &rel.Slug, &rel.Title, &rel.ReleaseType, &rel.ReleaseDate, &rel.CoverArtURL,
			&rel.Description, &rel.RecordLabel, &rel.UPC, &rel.StreamingLinks, &rel.Credits,
			&rel.IsFeatured, &rel.IsPublished, &rel.CreatedAt, &rel.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, rel)
	}
	return items, total, nil
}

func (r *FanPortalRepository) ListOrdersByEmail(ctx context.Context, email string, p domain.PageParams) ([]domain.Order, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE LOWER(customer_email) = LOWER($1)`, email).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, order_number, customer_email, customer_name, shipping_address, subtotal_cents,
		       shipping_cents, total_cents, currency, payment_provider, payment_intent_id,
		       tracking_number, status, created_at, updated_at
		FROM orders
		WHERE LOWER(customer_email) = LOWER($1)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, email, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Order, 0)
	for rows.Next() {
		var o domain.Order
		if err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.CustomerEmail, &o.CustomerName, &o.ShippingAddress,
			&o.SubtotalCents, &o.ShippingCents, &o.TotalCents, &o.Currency, &o.PaymentProvider,
			&o.PaymentIntentID, &o.TrackingNumber, &o.Status, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, o)
	}
	return items, total, nil
}

func (r *FanPortalRepository) GetOrCreateMembership(ctx context.Context, userID uuid.UUID) (*FanMembership, error) {
	m := &FanMembership{}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO fan_memberships (user_id, tier, status)
		VALUES ($1, 'free', 'active')
		ON CONFLICT (user_id) DO UPDATE SET user_id = EXCLUDED.user_id
		RETURNING id, user_id, tier, status, provider, provider_subscription_id, current_period_end, created_at, updated_at
	`, userID).Scan(
		&m.ID, &m.UserID, &m.Tier, &m.Status, &m.Provider, &m.ProviderSubscriptionID,
		&m.CurrentPeriodEnd, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return m, nil
}

func (r *FanPortalRepository) ListExclusiveAnnouncements(ctx context.Context, tier string, p domain.PageParams) ([]domain.Announcement, int64, error) {
	allowedTiers := []string{"all", "free"}
	switch tier {
	case "vip":
		allowedTiers = append(allowedTiers, "vip")
	case "inner_circle":
		allowedTiers = append(allowedTiers, "vip", "inner_circle")
	}

	var total int64
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM announcements
		WHERE is_exclusive = TRUE
		  AND published_at IS NOT NULL AND published_at <= NOW()
		  AND audience_tier = ANY($1)
	`, allowedTiers).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, title, body, audience_tier, is_exclusive, media_url, published_at, created_by, created_at, updated_at
		FROM announcements
		WHERE is_exclusive = TRUE
		  AND published_at IS NOT NULL AND published_at <= NOW()
		  AND audience_tier = ANY($1)
		ORDER BY published_at DESC
		LIMIT $2 OFFSET $3
	`, allowedTiers, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Announcement, 0)
	for rows.Next() {
		var a domain.Announcement
		if err := rows.Scan(
			&a.ID, &a.Title, &a.Body, &a.AudienceTier, &a.IsExclusive, &a.MediaURL,
			&a.PublishedAt, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, a)
	}
	return items, total, nil
}
