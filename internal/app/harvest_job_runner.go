package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
)

type harvestPreflightKey struct{}
type harvestResultKey struct{}
type harvestRootKey struct{}

func harvestResult(ctx context.Context) *HarvestAttempt {
	result, _ := ctx.Value(harvestResultKey{}).(*HarvestAttempt)
	return result
}

// KlaraHarvestJobRunner adapts the verified local Klara route for desktop jobs.
type KlaraHarvestJobRunner struct {
	Root string
	Log  *slog.Logger
	Idle func() bool
}

// Acquire checks the legacy workflow is idle before the job service reserves input.
func (r KlaraHarvestJobRunner) Acquire(context.Context) (func(), error) {
	if !r.Idle() {
		return nil, errors.New("Open D2R 3.4.95032 and stop any active desktop workflow.")
	}
	return func() {}, nil
}

// CheckReady validates the configured route and live starting state without input.
func (r KlaraHarvestJobRunner) CheckReady(ctx context.Context) error {
	if !r.Idle() {
		return errors.New("Open D2R 3.4.95032 and stop any active desktop workflow.")
	}
	return r.run(context.WithValue(ctx, harvestPreflightKey{}, true), false)
}

// RunAttempt executes one guarded harvest and reports verified milestones.
func (r KlaraHarvestJobRunner) RunAttempt(ctx context.Context) HarvestAttempt {
	rings, amulets := 0, 0
	smallCharms, grandCharms := 0, 0
	result := HarvestAttempt{Runes: []string{}, Deposits: []string{}, Rings: &rings, Amulets: &amulets,
		SmallCharmsFound: &smallCharms, GrandCharmsFound: &grandCharms}
	if err := r.run(context.WithValue(ctx, harvestResultKey{}, &result), true); err != nil {
		result.Reason = err.Error()
	}
	return result
}

func (r KlaraHarvestJobRunner) run(ctx context.Context, cast bool) error {
	dir := filepath.Join(r.Root, "configs", "harvest", "klara")
	cells, configured, err := loadKlaraLootCells(dir)
	if err != nil {
		return err
	}
	if configured {
		ctx = context.WithValue(ctx, klaraLootCellsKey{}, cells)
	}
	ctx = context.WithValue(ctx, harvestRootKey{}, r.Root)
	return RunKlaraTeleportTrial(ctx, r.Log,
		filepath.Join(dir, "lower-kurast.yaml"), filepath.Join(dir, "spawn-waypoint.yaml"), "", "",
		filepath.Join(dir, "chests.json"), 7, cast,
		false, false, false, false, false, false, false, false, true, false, false, false, false, true)
}
