package competition

import (
	"context"
	"log"
	"time"

	"github.com/codelif/type/internal/db/sqlc"
)

// Scheduler periodically promotes scheduled competitions to open and closes
// those whose window has elapsed. Closing only stops new reserves; in-flight
// runs are allowed to finish by the run engine (§6).
type Scheduler struct {
	q        *sqlc.Queries
	svc      *Service
	interval time.Duration
}

// NewScheduler builds a lifecycle scheduler.
func NewScheduler(q *sqlc.Queries, svc *Service, interval time.Duration) *Scheduler {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &Scheduler{q: q, svc: svc, interval: interval}
}

// Run blocks until ctx is cancelled, ticking every interval.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	toOpen, err := s.q.ListScheduledToOpen(ctx)
	if err != nil {
		log.Printf("scheduler: list to open: %v", err)
	}
	for _, c := range toOpen {
		if err := s.svc.SetStatus(ctx, c.ID, StatusOpen); err != nil {
			log.Printf("scheduler: open %s: %v", c.ID, err)
			continue
		}
		log.Printf("scheduler: opened competition %s", c.ID)
	}

	toClose, err := s.q.ListOpenToClose(ctx)
	if err != nil {
		log.Printf("scheduler: list to close: %v", err)
	}
	for _, c := range toClose {
		if err := s.svc.SetStatus(ctx, c.ID, StatusClosed); err != nil {
			log.Printf("scheduler: close %s: %v", c.ID, err)
			continue
		}
		log.Printf("scheduler: closed competition %s", c.ID)
	}
}
