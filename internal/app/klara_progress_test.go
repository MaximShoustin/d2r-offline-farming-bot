package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestKlaraProgressWatchdog(t *testing.T) {
	parent := context.Background()
	ctx, stop := startKlaraProgress(parent, time.Millisecond)
	defer stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stalled route was not canceled")
	}
	if !errors.Is(klaraProgressFailure(ctx, ctx.Err()), errKlaraNoProgress) || parent.Err() != nil {
		t.Fatal("stall must retain its cause and leave the recovery context usable")
	}
}
