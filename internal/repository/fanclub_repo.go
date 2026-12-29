package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FanClubRepository struct {
	pool *pgxpool.Pool
}

func NewFanClubRepository(pool *pgxpool.Pool) *FanClubRepository {
	return &FanClubRepository{pool: pool}
}

func (r *FanClubRepository) UpsertSubscriber(ctx context.Context, sub *domain.Subscriber) error {
	if sub.Tier == "" {
		sub.Tier = "free"
	}
	if sub.Source == "" {
		sub.Source = "website"
	}
	if sub.Tags == nil {
		sub.Tags = []string{}
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO subscribers (email, full_name, tier, status, source, country, tags, unsubscribe_token)
		VALUES (LOWER($1), $2, $3, 'active', $4, $5, $6, $7)
		ON CONFLICT (email) DO UPDATE SET
			full_name = COALESCE(NULLIF(EXCLUDED.full_name, ''), subscribers.full_name),
			country = COALESCE(NULLIF(EXCLUDED.country, ''), subscribers.country),
			status = 'active',
			unsubscribed_at = NULL
		RETURNING id, status, subscribed_at, created_at, updated_at
	`, sub.Email, sub.FullName, sub.Tier, sub.Source, sub.Country, sub.Tags, sub.UnsubscribeToken,
	).Scan(&sub.ID, &sub.Status, &sub.SubscribedAt, &sub.CreatedAt, &sub.UpdatedAt)
	return mapPGError(err)
}

func (r *FanClubRepository) UnsubscribeByToken(ctx context.Context, token string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE subscribers
		SET status = 'unsubscribed', unsubscribed_at = NOW()
		WHERE unsubscribe_token = $1
	`, token)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *FanClubRepository) ListSubscribers(ctx context.Context, status, tier string, p domain.PageParams) ([]domain.Subscriber, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM subscribers
		WHERE ($1::text = '' OR status = $1)
		  AND ($2::text = '' OR tier = $2)
	`, status, tier).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, email, full_name, tier, status, source, country, tags, subscribed_at, unsubscribed_at, created_at, updated_at
		FROM subscribers
		WHERE ($1::text = '' OR status = $1)
		  AND ($2::text = '' OR tier = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, status, tier, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Subscriber, 0)
	for rows.Next() {
		var s domain.Subscriber
		if err := rows.Scan(
			&s.ID, &s.Email, &s.FullName, &s.Tier, &s.Status, &s.Source, &s.Country,
			&s.Tags, &s.SubscribedAt, &s.UnsubscribedAt, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, s)
	}
	return items, total, nil
}

func (r *FanClubRepository) CreateAnnouncement(ctx context.Context, a *domain.Announcement) error {
	if a.AudienceTier == "" {
		a.AudienceTier = "all"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO announcements (title, body, audience_tier, is_exclusive, media_url, published_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`, a.Title, a.Body, a.AudienceTier, a.IsExclusive, a.MediaURL, a.PublishedAt, a.CreatedBy,
	).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
	return mapPGError(err)
}

func (r *FanClubRepository) ListAnnouncements(ctx context.Context, publishedOnly bool, p domain.PageParams) ([]domain.Announcement, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM announcements
		WHERE ($1::bool = FALSE OR (published_at IS NOT NULL AND published_at <= NOW()))
	`, publishedOnly).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, title, body, audience_tier, is_exclusive, media_url, published_at, created_by, created_at, updated_at
		FROM announcements
		WHERE ($1::bool = FALSE OR (published_at IS NOT NULL AND published_at <= NOW()))
		ORDER BY COALESCE(published_at, created_at) DESC
		LIMIT $2 OFFSET $3
	`, publishedOnly, p.Limit, p.Offset())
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

func (r *FanClubRepository) DeleteAnnouncement(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM announcements WHERE id = $1`, id)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
