package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DiscographyRepository struct {
	pool *pgxpool.Pool
}

func NewDiscographyRepository(pool *pgxpool.Pool) *DiscographyRepository {
	return &DiscographyRepository{pool: pool}
}

func (r *DiscographyRepository) ListReleases(ctx context.Context, publishedOnly bool, releaseType string, p domain.PageParams) ([]domain.Release, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM releases
		WHERE ($1::bool = FALSE OR is_published = TRUE)
		  AND ($2::text = '' OR release_type = $2)
	`, publishedOnly, releaseType).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, title, release_type, TO_CHAR(release_date, 'YYYY-MM-DD'), cover_art_url, description,
		       record_label, upc, streaming_links, credits, is_featured, is_published, created_at, updated_at
		FROM releases
		WHERE ($1::bool = FALSE OR is_published = TRUE)
		  AND ($2::text = '' OR release_type = $2)
		ORDER BY is_featured DESC, release_date DESC
		LIMIT $3 OFFSET $4
	`, publishedOnly, releaseType, p.Limit, p.Offset())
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

func (r *DiscographyRepository) GetReleaseBySlugOrID(ctx context.Context, identifier string, publishedOnly bool) (*domain.Release, error) {
	rel := &domain.Release{}
	query := `
		SELECT id, slug, title, release_type, TO_CHAR(release_date, 'YYYY-MM-DD'), cover_art_url, description,
		       record_label, upc, streaming_links, credits, is_featured, is_published, created_at, updated_at
		FROM releases
		WHERE (slug = $1 OR id::text = $1)
		  AND ($2::bool = FALSE OR is_published = TRUE)
	`
	err := r.pool.QueryRow(ctx, query, identifier, publishedOnly).Scan(
		&rel.ID, &rel.Slug, &rel.Title, &rel.ReleaseType, &rel.ReleaseDate, &rel.CoverArtURL,
		&rel.Description, &rel.RecordLabel, &rel.UPC, &rel.StreamingLinks, &rel.Credits,
		&rel.IsFeatured, &rel.IsPublished, &rel.CreatedAt, &rel.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}

	tracks, err := r.ListTracksByRelease(ctx, rel.ID)
	if err != nil {
		return nil, err
	}
	rel.Tracks = tracks
	return rel, nil
}

func (r *DiscographyRepository) CreateRelease(ctx context.Context, rel *domain.Release) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO releases (slug, title, release_type, release_date, cover_art_url, description, record_label, upc, streaming_links, credits, is_featured, is_published)
		VALUES ($1, $2, $3, $4::date, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, created_at, updated_at
	`, rel.Slug, rel.Title, rel.ReleaseType, rel.ReleaseDate, rel.CoverArtURL, rel.Description,
		rel.RecordLabel, rel.UPC, defaultJSON(rel.StreamingLinks, "{}"), defaultJSON(rel.Credits, "{}"),
		rel.IsFeatured, rel.IsPublished,
	).Scan(&rel.ID, &rel.CreatedAt, &rel.UpdatedAt)
	return mapPGError(err)
}

func (r *DiscographyRepository) UpdateRelease(ctx context.Context, rel *domain.Release) error {
	err := r.pool.QueryRow(ctx, `
		UPDATE releases
		SET slug = $2, title = $3, release_type = $4, release_date = $5::date, cover_art_url = $6,
		    description = $7, record_label = $8, upc = $9, streaming_links = $10, credits = $11,
		    is_featured = $12, is_published = $13
		WHERE id = $1
		RETURNING updated_at
	`, rel.ID, rel.Slug, rel.Title, rel.ReleaseType, rel.ReleaseDate, rel.CoverArtURL, rel.Description,
		rel.RecordLabel, rel.UPC, defaultJSON(rel.StreamingLinks, "{}"), defaultJSON(rel.Credits, "{}"),
		rel.IsFeatured, rel.IsPublished,
	).Scan(&rel.UpdatedAt)
	return mapPGError(err)
}

func (r *DiscographyRepository) DeleteRelease(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM releases WHERE id = $1`, id)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *DiscographyRepository) ListTracksByRelease(ctx context.Context, releaseID uuid.UUID) ([]domain.Track, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, release_id, track_number, title, duration_seconds, isrc, explicit,
		       preview_audio_url, lyrics, featured_artists, streaming_links, created_at, updated_at
		FROM tracks
		WHERE release_id = $1
		ORDER BY track_number ASC
	`, releaseID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	tracks := make([]domain.Track, 0)
	for rows.Next() {
		var t domain.Track
		if err := rows.Scan(
			&t.ID, &t.ReleaseID, &t.TrackNumber, &t.Title, &t.DurationSeconds, &t.ISRC,
			&t.Explicit, &t.PreviewAudioURL, &t.Lyrics, &t.FeaturedArtists, &t.StreamingLinks,
			&t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		tracks = append(tracks, t)
	}
	return tracks, nil
}

func (r *DiscographyRepository) AddTrack(ctx context.Context, t *domain.Track) error {
	artists := t.FeaturedArtists
	if artists == nil {
		artists = []string{}
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO tracks (release_id, track_number, title, duration_seconds, isrc, explicit, preview_audio_url, lyrics, featured_artists, streaming_links)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at
	`, t.ReleaseID, t.TrackNumber, t.Title, t.DurationSeconds, t.ISRC, t.Explicit,
		t.PreviewAudioURL, t.Lyrics, artists, defaultJSON(t.StreamingLinks, "{}"),
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
	return mapPGError(err)
}

func (r *DiscographyRepository) DeleteTrack(ctx context.Context, trackID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM tracks WHERE id = $1`, trackID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
