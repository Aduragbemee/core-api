package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EventsRepository struct {
	pool *pgxpool.Pool
}

func NewEventsRepository(pool *pgxpool.Pool) *EventsRepository {
	return &EventsRepository{pool: pool}
}

func (r *EventsRepository) ListEvents(ctx context.Context, publishedOnly bool, status string, p domain.PageParams) ([]domain.Event, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM events
		WHERE ($1::bool = FALSE OR is_published = TRUE)
		  AND ($2::text = '' OR status = $2)
	`, publishedOnly, status).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, title, description, venue_name, venue_address, city, country,
		       event_date, doors_open_at, ticket_url, vip_ticket_url, poster_url, status,
		       is_featured, is_published, created_at, updated_at
		FROM events
		WHERE ($1::bool = FALSE OR is_published = TRUE)
		  AND ($2::text = '' OR status = $2)
		ORDER BY event_date ASC
		LIMIT $3 OFFSET $4
	`, publishedOnly, status, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Event, 0)
	for rows.Next() {
		var ev domain.Event
		if err := rows.Scan(
			&ev.ID, &ev.Slug, &ev.Title, &ev.Description, &ev.VenueName, &ev.VenueAddress,
			&ev.City, &ev.Country, &ev.EventDate, &ev.DoorsOpenAt, &ev.TicketURL, &ev.VIPTicketURL,
			&ev.PosterURL, &ev.Status, &ev.IsFeatured, &ev.IsPublished, &ev.CreatedAt, &ev.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, ev)
	}
	return items, total, nil
}

func (r *EventsRepository) GetEvent(ctx context.Context, identifier string, publishedOnly bool) (*domain.Event, error) {
	ev := &domain.Event{}
	err := r.pool.QueryRow(ctx, `
		SELECT id, slug, title, description, venue_name, venue_address, city, country,
		       event_date, doors_open_at, ticket_url, vip_ticket_url, poster_url, status,
		       is_featured, is_published, created_at, updated_at
		FROM events
		WHERE (slug = $1 OR id::text = $1)
		  AND ($2::bool = FALSE OR is_published = TRUE)
	`, identifier, publishedOnly).Scan(
		&ev.ID, &ev.Slug, &ev.Title, &ev.Description, &ev.VenueName, &ev.VenueAddress,
		&ev.City, &ev.Country, &ev.EventDate, &ev.DoorsOpenAt, &ev.TicketURL, &ev.VIPTicketURL,
		&ev.PosterURL, &ev.Status, &ev.IsFeatured, &ev.IsPublished, &ev.CreatedAt, &ev.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return ev, nil
}

func (r *EventsRepository) CreateEvent(ctx context.Context, ev *domain.Event) error {
	if ev.Status == "" {
		ev.Status = "upcoming"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO events (slug, title, description, venue_name, venue_address, city, country, event_date, doors_open_at, ticket_url, vip_ticket_url, poster_url, status, is_featured, is_published)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id, created_at, updated_at
	`, ev.Slug, ev.Title, ev.Description, ev.VenueName, ev.VenueAddress, ev.City, ev.Country,
		ev.EventDate, ev.DoorsOpenAt, ev.TicketURL, ev.VIPTicketURL, ev.PosterURL, ev.Status,
		ev.IsFeatured, ev.IsPublished,
	).Scan(&ev.ID, &ev.CreatedAt, &ev.UpdatedAt)
	return mapPGError(err)
}

func (r *EventsRepository) UpdateEvent(ctx context.Context, ev *domain.Event) error {
	err := r.pool.QueryRow(ctx, `
		UPDATE events
		SET slug = $2, title = $3, description = $4, venue_name = $5, venue_address = $6,
		    city = $7, country = $8, event_date = $9, doors_open_at = $10, ticket_url = $11,
		    vip_ticket_url = $12, poster_url = $13, status = $14, is_featured = $15, is_published = $16
		WHERE id = $1
		RETURNING updated_at
	`, ev.ID, ev.Slug, ev.Title, ev.Description, ev.VenueName, ev.VenueAddress, ev.City, ev.Country,
		ev.EventDate, ev.DoorsOpenAt, ev.TicketURL, ev.VIPTicketURL, ev.PosterURL, ev.Status,
		ev.IsFeatured, ev.IsPublished,
	).Scan(&ev.UpdatedAt)
	return mapPGError(err)
}

func (r *EventsRepository) DeleteEvent(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, id)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
