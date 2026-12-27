package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/pathing"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/process"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/town"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func runKlaraStashHandoff(ctx context.Context, log *slog.Logger, route town.SystemEgressRoute,
	proc *process.Service, probe *memory.ProbeReader, ctrl *input.Controller, ticks <-chan time.Time, start world.State, cast bool,
	collected []world.Item,
) error {
	if err := runKlaraStashWalk(ctx, log, route, proc, probe, ctrl, ticks, start, cast); err != nil || !cast {
		return err
	}
	var runes, personal []world.Item
	for _, item := range collected {
		if allowed, ok := ctx.Value(klaraLootCellsKey{}).(klaraLootCells); ok {
			if cells := klaraItemCells(item); cells == 0 || cells&^allowed.loot != 0 {
				return fmt.Errorf("stash transfer refused outside the allowed inventory cells")
			}
		}
		if klaraPersonalLoot(item) {
			personal = append(personal, item)
		} else {
			runes = append(runes, item)
		}
	}
	if len(runes) != 0 {
		if err := runKlaraSelectRunes(ctx, log, proc, probe, ctrl, ticks, cast, true); err != nil {
			return err
		}
		if err := runKlaraHarvestDeposits(ctx, log, proc, probe, ctrl, ticks, runes); err != nil {
			return err
		}
	}
	if len(personal) == 0 {
		return nil
	}
	return depositKlaraPersonalLoot(ctx, log, proc, probe, ctrl, ticks, personal)
}

func runKlaraStashWalk(parent context.Context, log *slog.Logger, route town.SystemEgressRoute,
	proc *process.Service, probe *memory.ProbeReader, ctrl *input.Controller, ticks <-chan time.Time, start world.State, cast bool,
) error {
	// The verified spawn-to-waypoint recording passes just south of the stash.
	// Stop at that recorded point and confirm the stash unit before clicking.
	approach := world.Position{X: 5141, Y: 5060}
	stash := world.Position{X: 5141, Y: 5057}
	var points []world.Position
	for _, point := range route.Points {
		pos := world.Position{X: point.X, Y: point.Y}
		points = append(points, pos)
		if pos == approach {
			break
		}
	}
	if len(points) < 2 || points[len(points)-1] != approach {
		return fmt.Errorf("stash walk requires the recorded Kurast Docks stash approach")
	}
	if err := verifyKlaraTrialIdentity(start, world.KurastDocks); err != nil {
		return err
	}
	if start.UI.WaypointOpen || world.Distance(start.Player.Position, points[0]) > 5 {
		return fmt.Errorf("stash walk requires the recorded town spawn and closed panels")
	}
	log.Info("stash walk preflight passed", "input", cast, "points", len(points), "start", start.Player.Position)
	if !cast {
		return nil
	}

	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	cfg := pathing.DefaultConfig()
	cfg.Projection.TileWidth *= 1.5
	cfg.Projection.TileHeight *= 1.5
	cfg.TownWalk.ArrivalDistance = 4
	walker := pathing.NewAreaTownRouteWalker(log, &townTrialMouseMove{Controller: ctrl, ctx: ctx}, cfg, world.KurastDocks, points)
	clicker := pathing.NewEntityClicker(log, ctrl, cfg.Projector(), cfg.Click)
	arrived := false
	var clickedAt time.Time
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("stash walk did not finish: %w", ctx.Err())
		case <-ticks:
		}
		if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
			return fmt.Errorf("stash walk lost Diablo focus or process")
		}
		raw := probe.Snapshot()
		state := world.FromSnapshot(raw)
		check := state
		check.UI.StashOpen = false
		check.UI.InventoryOpen = false
		if err := verifyKlaraTrialIdentity(check, world.KurastDocks); err != nil {
			return err
		}
		if state.UI.WaypointOpen {
			return fmt.Errorf("stash walk found an unexpected waypoint panel")
		}
		if !clickedAt.IsZero() {
			if state.UI.StashOpen && state.UI.InventoryOpen {
				tab, err := probe.InspectCollectionTab(raw)
				if err != nil {
					return fmt.Errorf("stash opened but active tab could not be verified: %w", err)
				}
				log.Info("stash walk verified open stash", "tab", tab, "position", state.Player.Position)
				return nil
			}
			if time.Since(clickedAt) > 3*time.Second {
				return fmt.Errorf("stash walk click did not open the stash")
			}
			continue
		}
		if state.UI.StashOpen || state.UI.InventoryOpen {
			return fmt.Errorf("stash walk found an unexpected stash or inventory panel")
		}
		if !arrived {
			result := walker.TickRoute(ctx, state)
			if result.Done {
				if result.Status != pathing.TownWalkArrived {
					return fmt.Errorf("stash walk stopped: %s (%s)", result.Status, result.Reason)
				}
				arrived = true
			}
			continue
		}
		obj, ok := state.NearestObject(world.ObjectKindPersonalStash)
		if !ok || obj.Position != stash {
			return fmt.Errorf("stash walk could not verify the stash at the recorded map position")
		}
		result, err := clicker.Tick(state, pathing.ClickTarget{
			UnitID: obj.UnitID, UnitType: world.HoverUnitTypeObject, Name: obj.Name, Position: stash,
		}, 7)
		if err != nil {
			return fmt.Errorf("stash walk click: %w", err)
		}
		if result.Done {
			if result.Status != pathing.ClickHit {
				return fmt.Errorf("stash walk click stopped: %s", result.Status)
			}
			clickedAt = time.Now()
		}
	}
}

func runKlaraSelectRunes(parent context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, cast, allowRunesAlreadyActive bool,
) error {
	read := func() (string, error) {
		if proc.Poll().State != process.StateAttached || (cast && !ctrl.Foreground()) {
			return "", fmt.Errorf("Runes selection lost the Diablo process or focus")
		}
		raw := probe.Snapshot()
		state := world.FromSnapshot(raw)
		if !state.UI.StashOpen || !state.UI.InventoryOpen || state.UI.WaypointOpen ||
			len(state.ItemsByLocation(world.ItemLocationCursor)) != 0 {
			return "", fmt.Errorf("Runes selection requires the open stash and an empty cursor")
		}
		state.UI.StashOpen = false
		state.UI.InventoryOpen = false
		if err := verifyKlaraTrialIdentity(state, world.KurastDocks); err != nil {
			return "", err
		}
		return probe.InspectCollectionTab(raw)
	}
	tab, err := read()
	if err != nil {
		return err
	}
	if allowRunesAlreadyActive && tab == string(world.StorageTabRunes) {
		return nil
	}
	if tab != string(world.StorageTabBasic) {
		return fmt.Errorf("Runes selection trial requires Basic active, observed %q", tab)
	}
	log.Info("Runes selection preflight passed", "input", cast, "tab", tab)
	if !cast {
		return nil
	}

	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	// The current 1920×1080 stash capture places Runes at this tab center.
	if err := ctrl.ClickAtAfterMove(ctx, 598, 193, input.MouseLeft, 150*time.Millisecond); err != nil {
		return fmt.Errorf("select Runes tab: %w", err)
	}
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("Runes tab selection not confirmed: %w", ctx.Err())
		case <-ticks:
		}
		tab, err := read()
		if err == nil && tab == string(world.StorageTabRunes) {
			log.Info("Runes tab selection verified")
			return nil
		}
	}
}
