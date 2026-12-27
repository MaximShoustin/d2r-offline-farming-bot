package app

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

const klaraProgressTimeout = 15 * time.Second

var errKlaraNoProgress = errors.New("Lower Kurast made no verified progress for 15 seconds")

type klaraProgressKey struct{}

type klaraProgress struct {
	start time.Time
	last  atomic.Int64
}

func startKlaraProgress(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	progress := &klaraProgress{start: time.Now()}
	go func() {
		ticker := time.NewTicker(min(100*time.Millisecond, timeout))
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if time.Since(progress.start)-time.Duration(progress.last.Load()) >= timeout {
					cancel(errKlaraNoProgress)
					return
				}
			}
		}
	}()
	return context.WithValue(ctx, klaraProgressKey{}, progress), func() { cancel(context.Canceled) }
}

func markKlaraProgress(ctx context.Context) {
	if progress, ok := ctx.Value(klaraProgressKey{}).(*klaraProgress); ok {
		progress.last.Store(int64(time.Since(progress.start)))
	}
}

func klaraProgressFailure(ctx context.Context, failure error) error {
	if errors.Is(context.Cause(ctx), errKlaraNoProgress) {
		return errors.Join(errKlaraNoProgress, failure)
	}
	return failure
}
