package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
)

type Job func(ctx context.Context) error

type Scheduler struct {
	cron *cron.Cron
}

func New() *Scheduler {
	s := &Scheduler{cron: cron.New(cron.WithSeconds())}
	s.cron.Start()
	return s
}

func (s *Scheduler) AddAt(ctx context.Context, localTime string, job Job) (cron.EntryID, error) {
	hour, minute, err := parseHHMM(localTime)
	if err != nil {
		return 0, err

	}
	// Jitter: +0..119 seconds, deterministic from hour/minute
	second := (hour*60 + minute) % 120
	spec := fmt.Sprintf("%d %d %d * * *", second, minute, hour)
	return s.cron.AddFunc(spec, func() {
		_ = job(ctx)
	})
}

func parseHHMM(s string) (int, int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, 0, err
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("invalid time %q", s)
	}
	return h, m, nil
}

func (s *Scheduler) Start() {}

func (s *Scheduler) Stop() context.Context { return s.cron.Stop() }

func (s *Scheduler) Next(id cron.EntryID) time.Time {
	return s.cron.Entry(id).Next
}
