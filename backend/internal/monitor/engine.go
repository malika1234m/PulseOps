package monitor

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type Store interface {
	Due(context.Context, int) ([]Target, error)
	Record(context.Context, Target, Result) (bool, error)
	Prune(context.Context, time.Time) error
}

type Engine struct {
	Store     Store
	Workers   int
	Retention time.Duration
	Check     func(context.Context, Target) Result
	Changed   func(int64)
}

func (e Engine) Run(ctx context.Context) {
	jobs := make(chan Target, e.Workers)
	var workers sync.WaitGroup
	// The lock covers both admission to the queue and removal after persistence.
	active := make(map[int64]bool)
	var mu sync.Mutex
	for range e.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for target := range jobs {
				if ctx.Err() == nil {
					result := e.runCheck(ctx, target)
					if ctx.Err() == nil {
						changed, err := e.Store.Record(ctx, target, result)
						if err != nil {
							slog.Error("persist check", "monitor", target.ID, "error", err)
						}
						if changed {
							e.Changed(target.UserID)
						}
					}
				}
				mu.Lock()
				delete(active, target.ID)
				mu.Unlock()
			}
		}()
	}
	defer func() { close(jobs); workers.Wait() }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	retention := time.NewTicker(time.Hour)
	defer retention.Stop()
	prune := func() {
		if err := e.Store.Prune(ctx, time.Now().Add(-e.Retention)); err != nil && ctx.Err() == nil {
			slog.Error("retention", "error", err)
		}
	}
	prune()
	for {
		select {
		case <-ctx.Done():
			return
		case <-retention.C:
			prune()
		case <-tick.C:
			targets, err := e.Store.Due(ctx, e.Workers*3)
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("schedule", "error", err)
				}
				continue
			}
			mu.Lock()
			for _, target := range targets {
				if active[target.ID] {
					continue
				}
				select {
				case jobs <- target:
					active[target.ID] = true
				default:
				}
			}
			mu.Unlock()
		}
	}
}

func (e Engine) runCheck(ctx context.Context, target Target) Result {
	result := e.Check(ctx, target)
	// Automatically retry read-only checks, never a potentially mutating request.
	if target.Method != "GET" && target.Method != "HEAD" {
		return result
	}
	for _, delay := range []time.Duration{250 * time.Millisecond, 500 * time.Millisecond} {
		if result.Success || (result.Status != 0 && result.Status < 500) || ctx.Err() != nil {
			break
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result
		case <-timer.C:
			result = e.Check(ctx, target)
		}
	}
	return result
}
