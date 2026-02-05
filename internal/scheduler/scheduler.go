package scheduler

import (
	"context"
	"time"
)

type Runner func(context.Context) error

type Scheduler struct {
	Interval time.Duration
	Runner   Runner
}

func (s Scheduler) Start(ctx context.Context) {
	if s.Interval <= 0 || s.Runner == nil {
		return
	}
	_ = s.Runner(ctx)
	ticker := time.NewTicker(s.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.Runner(ctx)
		}
	}
}
