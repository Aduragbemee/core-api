package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/Aduragbemee/core-api/internal/mailer"
	"github.com/Aduragbemee/core-api/internal/repository"
)

type Scheduler struct {
	authRepo      *repository.AuthRepository
	merchRepo     *repository.MerchRepository
	analyticsRepo *repository.AnalyticsRepository
	emailRepo     *repository.EmailQueueRepository
	mailer        mailer.Sender
	logger        *slog.Logger
}

func NewScheduler(
	authRepo *repository.AuthRepository,
	merchRepo *repository.MerchRepository,
	analyticsRepo *repository.AnalyticsRepository,
	emailRepo *repository.EmailQueueRepository,
	mailSender mailer.Sender,
	logger *slog.Logger,
) *Scheduler {
	return &Scheduler{
		authRepo:      authRepo,
		merchRepo:     merchRepo,
		analyticsRepo: analyticsRepo,
		emailRepo:     emailRepo,
		mailer:        mailSender,
		logger:        logger,
	}
}

// Start runs automated background maintenance and email queue jobs until ctx is cancelled.
func (s *Scheduler) Start(ctx context.Context) {
	emailTicker := time.NewTicker(5 * time.Second)
	orderTicker := time.NewTicker(5 * time.Minute)
	eventTicker := time.NewTicker(15 * time.Minute)
	cleanupTicker := time.NewTicker(1 * time.Hour)
	defer emailTicker.Stop()
	defer orderTicker.Stop()
	defer eventTicker.Stop()
	defer cleanupTicker.Stop()

	s.logger.Info("background automation worker started")

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("background automation worker stopped")
			return

		case <-emailTicker.C:
			s.processEmailQueue(ctx)

		case <-orderTicker.C:
			if n, err := s.merchRepo.ExpireStalePendingOrders(ctx, 30*time.Minute); err != nil {
				s.logger.Error("worker: failed to expire stale orders", "error", err)
			} else if n > 0 {
				s.logger.Info("worker: expired stale pending orders and restored inventory", "count", n)
			}

		case <-eventTicker.C:
			if n, err := s.analyticsRepo.MarkPastEventsCompleted(ctx); err != nil {
				s.logger.Error("worker: failed to mark past events completed", "error", err)
			} else if n > 0 {
				s.logger.Info("worker: marked past events as completed", "count", n)
			}

		case <-cleanupTicker.C:
			if n, err := s.authRepo.PurgeExpiredRefreshTokens(ctx); err != nil {
				s.logger.Error("worker: failed to purge refresh tokens", "error", err)
			} else if n > 0 {
				s.logger.Info("worker: purged expired refresh tokens", "count", n)
			}
			if n, err := s.merchRepo.PurgeExpiredIdempotencyKeys(ctx); err != nil {
				s.logger.Error("worker: failed to purge idempotency keys", "error", err)
			} else if n > 0 {
				s.logger.Info("worker: purged expired idempotency keys", "count", n)
			}
		}
	}
}

func (s *Scheduler) processEmailQueue(ctx context.Context) {
	if s.emailRepo == nil || s.mailer == nil {
		return
	}
	jobs, err := s.emailRepo.ClaimBatch(ctx, 20)
	if err != nil {
		s.logger.Error("worker: failed to claim email jobs", "error", err)
		return
	}
	for _, job := range jobs {
		err := s.mailer.Send(ctx, mailer.Message{
			To:      job.ToEmail,
			Subject: job.Subject,
			HTML:    job.HTMLBody,
		})
		if err != nil {
			s.logger.Warn("worker: email dispatch failed", "job_id", job.ID, "attempt", job.Attempts, "error", err)
			_ = s.emailRepo.MarkFailed(ctx, job.ID, job.Attempts, job.MaxAttempts, err.Error())
			continue
		}
		_ = s.emailRepo.MarkSent(ctx, job.ID)
	}
}
