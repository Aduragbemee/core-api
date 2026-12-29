package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BookingsRepository struct {
	pool *pgxpool.Pool
}

func NewBookingsRepository(pool *pgxpool.Pool) *BookingsRepository {
	return &BookingsRepository{pool: pool}
}

func (r *BookingsRepository) CreateBooking(ctx context.Context, b *domain.Booking) error {
	if b.Status == "" {
		b.Status = "new"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO bookings (reference_code, inquiry_type, full_name, email, phone, organization, event_date, event_location, budget_range, message, status)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::date, $8, $9, $10, $11)
		RETURNING id, created_at, updated_at
	`, b.ReferenceCode, b.InquiryType, b.FullName, b.Email, b.Phone, b.Organization,
		derefString(b.EventDate), b.EventLocation, b.BudgetRange, b.Message, b.Status,
	).Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt)
	return mapPGError(err)
}

func (r *BookingsRepository) ListBookings(ctx context.Context, status, inquiryType string, p domain.PageParams) ([]domain.Booking, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM bookings
		WHERE ($1::text = '' OR status = $1)
		  AND ($2::text = '' OR inquiry_type = $2)
	`, status, inquiryType).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, reference_code, inquiry_type, full_name, email, phone, organization,
		       TO_CHAR(event_date, 'YYYY-MM-DD'), event_location, budget_range, message,
		       status, internal_notes, assigned_to, created_at, updated_at
		FROM bookings
		WHERE ($1::text = '' OR status = $1)
		  AND ($2::text = '' OR inquiry_type = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, status, inquiryType, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Booking, 0)
	for rows.Next() {
		var b domain.Booking
		if err := rows.Scan(
			&b.ID, &b.ReferenceCode, &b.InquiryType, &b.FullName, &b.Email, &b.Phone,
			&b.Organization, &b.EventDate, &b.EventLocation, &b.BudgetRange, &b.Message,
			&b.Status, &b.InternalNotes, &b.AssignedTo, &b.CreatedAt, &b.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, b)
	}
	return items, total, nil
}

func (r *BookingsRepository) GetBooking(ctx context.Context, id uuid.UUID) (*domain.Booking, error) {
	b := &domain.Booking{}
	err := r.pool.QueryRow(ctx, `
		SELECT id, reference_code, inquiry_type, full_name, email, phone, organization,
		       TO_CHAR(event_date, 'YYYY-MM-DD'), event_location, budget_range, message,
		       status, internal_notes, assigned_to, created_at, updated_at
		FROM bookings
		WHERE id = $1
	`, id).Scan(
		&b.ID, &b.ReferenceCode, &b.InquiryType, &b.FullName, &b.Email, &b.Phone,
		&b.Organization, &b.EventDate, &b.EventLocation, &b.BudgetRange, &b.Message,
		&b.Status, &b.InternalNotes, &b.AssignedTo, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return b, nil
}

func (r *BookingsRepository) UpdateBookingWorkflow(ctx context.Context, id uuid.UUID, status, internalNotes string, assignedTo *uuid.UUID) (*domain.Booking, error) {
	b := &domain.Booking{}
	err := r.pool.QueryRow(ctx, `
		UPDATE bookings
		SET status = COALESCE(NULLIF($2, ''), status),
		    internal_notes = $3,
		    assigned_to = $4
		WHERE id = $1
		RETURNING id, reference_code, inquiry_type, full_name, email, phone, organization,
		          TO_CHAR(event_date, 'YYYY-MM-DD'), event_location, budget_range, message,
		          status, internal_notes, assigned_to, created_at, updated_at
	`, id, status, internalNotes, assignedTo).Scan(
		&b.ID, &b.ReferenceCode, &b.InquiryType, &b.FullName, &b.Email, &b.Phone,
		&b.Organization, &b.EventDate, &b.EventLocation, &b.BudgetRange, &b.Message,
		&b.Status, &b.InternalNotes, &b.AssignedTo, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return b, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
