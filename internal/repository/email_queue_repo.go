package repository

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EmailJob struct {
	ID           uuid.UUID
	ToEmail      string
	ToName       string
	Subject      string
	HTMLBody     string
	TemplateType string
	Attempts     int
	MaxAttempts  int
}

type EmailQueueRepository struct {
	pool *pgxpool.Pool
}

func NewEmailQueueRepository(pool *pgxpool.Pool) *EmailQueueRepository {
	return &EmailQueueRepository{pool: pool}
}

func (r *EmailQueueRepository) Enqueue(ctx context.Context, toEmail, toName, subject, htmlBody, templateType string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO email_jobs (to_email, to_name, subject, html_body, template_type)
		VALUES ($1, $2, $3, $4, $5)
	`, toEmail, toName, subject, htmlBody, templateType)
	return mapPGError(err)
}

// EnqueueBroadcast fans out a newsletter/campaign email to all active subscribers matching audienceTier ('all', 'free', 'vip', 'inner_circle').
func (r *EmailQueueRepository) EnqueueBroadcast(ctx context.Context, audienceTier, subject, htmlBody string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO email_jobs (to_email, to_name, subject, html_body, template_type)
		SELECT email, full_name, $2, $3, 'campaign_broadcast'
		FROM subscribers
		WHERE status = 'active'
		  AND ($1 = 'all' OR tier = $1)
	`, audienceTier, subject, htmlBody)
	if err != nil {
		return 0, mapPGError(err)
	}
	return tag.RowsAffected(), nil
}

// ClaimBatch atomically claims up to limit due email jobs using FOR UPDATE SKIP LOCKED.
func (r *EmailQueueRepository) ClaimBatch(ctx context.Context, limit int) ([]EmailJob, error) {
	rows, err := r.pool.Query(ctx, `
		WITH due AS (
			SELECT id
			FROM email_jobs
			WHERE status IN ('pending', 'failed') AND next_run_at <= NOW()
			ORDER BY next_run_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_jobs j
		SET status = 'processing', attempts = j.attempts + 1
		FROM due
		WHERE j.id = due.id
		RETURNING j.id, j.to_email, j.to_name, j.subject, j.html_body, j.template_type, j.attempts, j.max_attempts
	`, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	jobs := make([]EmailJob, 0)
	for rows.Next() {
		var j EmailJob
		if err := rows.Scan(&j.ID, &j.ToEmail, &j.ToName, &j.Subject, &j.HTMLBody, &j.TemplateType, &j.Attempts, &j.MaxAttempts); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

func (r *EmailQueueRepository) MarkSent(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE email_jobs SET status = 'sent', sent_at = NOW(), last_error = '' WHERE id = $1
	`, id)
	return mapPGError(err)
}

func (r *EmailQueueRepository) MarkFailed(ctx context.Context, id uuid.UUID, attempts, maxAttempts int, errMsg string) error {
	status := "failed"
	if attempts >= maxAttempts {
		status = "dead_letter"
	}
	backoff := time.Duration(math.Pow(2, float64(attempts))) * 30 * time.Second
	nextRun := time.Now().UTC().Add(backoff)
	_, err := r.pool.Exec(ctx, `
		UPDATE email_jobs
		SET status = $2, last_error = $3, next_run_at = $4
		WHERE id = $1
	`, id, status, errMsg, nextRun)
	return mapPGError(err)
}
