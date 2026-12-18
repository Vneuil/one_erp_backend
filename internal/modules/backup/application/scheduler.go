package application

import (
	"context"
	"log/slog"
	"time"
)

// BackupScheduler periodically checks whether any tenant's scheduled daily
// backup is due and runs pg_dump + R2 upload + retention pruning.
type BackupScheduler struct {
	uc     BackupUseCase
	stopCh chan struct{}
}

func NewBackupScheduler(uc BackupUseCase) *BackupScheduler {
	return &BackupScheduler{
		uc:     uc,
		stopCh: make(chan struct{}),
	}
}

func (s *BackupScheduler) Start() {
	go func() {
		// Short initial delay so HTTP server finishes startup before first check.
		select {
		case <-time.After(15 * time.Second):
		case <-s.stopCh:
			return
		}
		s.tick()

		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.tick()
			case <-s.stopCh:
				return
			}
		}
	}()
	slog.Info("backup scheduler started")
}

func (s *BackupScheduler) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	s.uc.RunScheduledTick(ctx, time.Now())
}

func (s *BackupScheduler) Stop() {
	select {
	case <-s.stopCh:
		return
	default:
		close(s.stopCh)
	}
}
