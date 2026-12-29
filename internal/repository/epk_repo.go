package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EPKRepository struct {
	pool *pgxpool.Pool
}

func NewEPKRepository(pool *pgxpool.Pool) *EPKRepository {
	return &EPKRepository{pool: pool}
}

func (r *EPKRepository) GetArtistProfile(ctx context.Context) (*domain.ArtistProfile, error) {
	p := &domain.ArtistProfile{}
	err := r.pool.QueryRow(ctx, `
		SELECT id, stage_name, tagline, bio_short, bio_long, genres, location,
		       booking_email, management_email, press_email, hero_image_url, epk_pdf_url,
		       social_links, press_quotes, achievements, updated_at
		FROM artist_profile
		ORDER BY updated_at DESC
		LIMIT 1
	`).Scan(
		&p.ID, &p.StageName, &p.Tagline, &p.BioShort, &p.BioLong, &p.Genres, &p.Location,
		&p.BookingEmail, &p.ManagementEmail, &p.PressEmail, &p.HeroImageURL, &p.EPKPdfURL,
		&p.SocialLinks, &p.PressQuotes, &p.Achievements, &p.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return p, nil
}

func (r *EPKRepository) UpdateArtistProfile(ctx context.Context, p *domain.ArtistProfile) error {
	genres := p.Genres
	if genres == nil {
		genres = []string{}
	}
	err := r.pool.QueryRow(ctx, `
		UPDATE artist_profile
		SET stage_name = $2, tagline = $3, bio_short = $4, bio_long = $5, genres = $6, location = $7,
		    booking_email = $8, management_email = $9, press_email = $10, hero_image_url = $11,
		    epk_pdf_url = $12, social_links = $13, press_quotes = $14, achievements = $15
		WHERE id = $1
		RETURNING updated_at
	`, p.ID, p.StageName, p.Tagline, p.BioShort, p.BioLong, genres, p.Location,
		p.BookingEmail, p.ManagementEmail, p.PressEmail, p.HeroImageURL, p.EPKPdfURL,
		defaultJSON(p.SocialLinks, "{}"), defaultJSON(p.PressQuotes, "[]"), defaultJSON(p.Achievements, "[]"),
	).Scan(&p.UpdatedAt)
	return mapPGError(err)
}

func (r *EPKRepository) ListMediaAssets(ctx context.Context, assetType string, epkOnly bool, p domain.PageParams) ([]domain.MediaAsset, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM media_assets
		WHERE ($1::text = '' OR asset_type = $1)
		  AND ($2::bool = FALSE OR is_epk = TRUE)
	`, assetType, epkOnly).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, asset_type, title, caption, url, thumbnail_url, storage_key, mime_type,
		       size_bytes, sort_order, is_featured, is_epk, metadata, created_at, updated_at
		FROM media_assets
		WHERE ($1::text = '' OR asset_type = $1)
		  AND ($2::bool = FALSE OR is_epk = TRUE)
		ORDER BY sort_order ASC, created_at DESC
		LIMIT $3 OFFSET $4
	`, assetType, epkOnly, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.MediaAsset, 0)
	for rows.Next() {
		var m domain.MediaAsset
		if err := rows.Scan(
			&m.ID, &m.AssetType, &m.Title, &m.Caption, &m.URL, &m.ThumbnailURL, &m.StorageKey,
			&m.MimeType, &m.SizeBytes, &m.SortOrder, &m.IsFeatured, &m.IsEPK, &m.Metadata,
			&m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, m)
	}
	return items, total, nil
}

func (r *EPKRepository) CreateMediaAsset(ctx context.Context, m *domain.MediaAsset) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO media_assets (asset_type, title, caption, url, thumbnail_url, storage_key, mime_type, size_bytes, sort_order, is_featured, is_epk, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, created_at, updated_at
	`, m.AssetType, m.Title, m.Caption, m.URL, m.ThumbnailURL, m.StorageKey, m.MimeType,
		m.SizeBytes, m.SortOrder, m.IsFeatured, m.IsEPK, defaultJSON(m.Metadata, "{}"),
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
	return mapPGError(err)
}

func (r *EPKRepository) DeleteMediaAsset(ctx context.Context, id uuid.UUID) (string, error) {
	var storageKey string
	err := r.pool.QueryRow(ctx, `DELETE FROM media_assets WHERE id = $1 RETURNING storage_key`, id).Scan(&storageKey)
	if err != nil {
		return "", mapPGError(err)
	}
	return storageKey, nil
}
