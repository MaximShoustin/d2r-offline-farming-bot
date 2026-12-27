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
	"github.com/Tyniann/d2r-offline-farming-bot/internal/tasks"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func runKlaraChestTrial(parent context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, number int, position world.Position, drops *[]world.Item,
) error {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	cfg := pathing.DefaultConfig()
	cfg.Projection.TileWidth *= 1.5
	cfg.Projection.TileHeight *= 1.5
	operator := newChestOperateAdapter(log, ctrl, cfg)
	log = log.With("chest", number)
	var unitID uint32
	var clicked bool
	var observeUntil time.Time
	seen := make(map[uint32]struct{})
	runes := 0
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("chest trial timed out: %w", ctx.Err())
		case <-ticks:
		}
		if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
			return fmt.Errorf("chest trial lost Diablo focus or process")
		}
		state := world.FromSnapshot(probe.Snapshot())
		if err := verifyKlaraTeleportTrialState(state); err != nil {
			return err
		}
		target, ok := klaraTrialChestAt(state, position)
		if !ok || (unitID != 0 && unitID != target.UnitID) {
			return fmt.Errorf("chest trial could not verify the recorded chest")
		}
		unitID = target.UnitID
		if !clicked {
			if target.Mode != 0 {
				return fmt.Errorf("chest trial requires the target chest to be closed")
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			result := operator.Tick(state, target, 7)
			if !result.Done {
				continue
			}
			if result.Status != tasks.ChestOperateClicked {
				return fmt.Errorf("chest trial interaction stopped: %s", result.Status)
			}
			for _, item := range state.GroundItems() {
				seen[item.UnitID] = struct{}{}
			}
			clicked = true
			continue
		}
		// Keep the click latched while waiting for the same unit to change mode.
		if target.Mode != 2 {
			if !observeUntil.IsZero() {
				return fmt.Errorf("chest trial lost the verified open state")
			}
			continue
		}
		if observeUntil.IsZero() {
			log.Info("chest opened", "unit_id", unitID, "position", position)
			markKlaraProgress(parent)
			if result := harvestResult(ctx); result != nil {
				result.Chests++
			}
			observeUntil = time.Now().Add(2 * time.Second)
		}
		for _, item := range state.GroundItems() {
			// The pre-click baseline excludes previously visible drops.
			// Leave room for a crowded pile to spread beyond the chest.
			const dropRadius = 16
			if _, exists := seen[item.UnitID]; exists || world.Distance(item.Position, position) > dropRadius {
				continue
			}
			if item.Code == "key" || klaraPersonalLoot(item) {
				seen[item.UnitID] = struct{}{}
				if item.Code == "cm1" || item.Code == "cm3" {
					if result := harvestResult(ctx); result != nil {
						count := result.SmallCharmsFound
						if item.Code == "cm3" {
							count = result.GrandCharmsFound
						}
						if count != nil {
							*count++
						}
					}
					log.Info("new nearby ground charm", "unit_id", item.UnitID, "code", item.Code, "position", item.Position)
				}
				if drops != nil && (item.Code == "key" || collectHarvestItem(ctx, item.Code)) {
					*drops = append(*drops, item)
				}
				continue
			}
			if item.Type != "rune" {
				continue
			}
			seen[item.UnitID] = struct{}{}
			runes++
			if drops != nil {
				*drops = append(*drops, item)
			}
			log.Info("new nearby ground rune", "unit_id", item.UnitID, "code", item.Code, "position", item.Position)
		}
		if !time.Now().Before(observeUntil) {
			log.Info("chest observation completed", "nearby_runes", runes)
			return nil
		}
	}
}

func klaraTrialChestAt(state world.State, position world.Position) (world.Object, bool) {
	var target world.Object
	for _, object := range state.Objects {
		if object.Position != position || object.Kind != world.ObjectKindSuperChest {
			continue
		}
		if target.UnitID != 0 {
			return world.Object{}, false
		}
		target = object
	}
	return target, target.UnitID != 0 && target.ModeKnown
}

func runKlaraRemainingChestTrial(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, window input.WindowInfo, ticks <-chan time.Time, start world.State, points []pathing.RoutePoint, cast bool,
) error {
	// Resume uses the verified seed and open first chest as its landmarks.
	// The waypoint layout anchor can be out of range from this position.
	chest, ok := klaraTrialChestAt(start, klaraChestPositions[0])
	second, secondKnown := klaraTrialChestAt(start, klaraChestPositions[1])
	atSecond := secondKnown && second.Mode == 0 && world.Distance(start.Player.Position, second.Position) <= 7
	if !ok || chest.Mode != 2 || (!atSecond && world.Distance(start.Player.Position, chest.Position) > 7) {
		return fmt.Errorf("remaining-chests trial requires the open first chest and a start beside chest one or closed chest two, observed position %v", start.Player.Position)
	}
	ends, err := klaraChestApproaches(points)
	if err != nil {
		return err
	}
	log.Info("remaining-chests preflight passed", "input", cast, "position", start.Player.Position)
	if !cast {
		return nil
	}
	return runKlaraChestRoute(ctx, log, proc, probe, ctrl, window, ticks, start, points, klaraChestPositions, ends, 1, atSecond, nil)
}

func klaraChestApproaches(points []pathing.RoutePoint) ([len(klaraChestPositions)]int, error) {
	var ends [len(klaraChestPositions)]int
	next := 0
	for i, position := range klaraChestPositions {
		bestDistance := 8.0
		end := -1
		for j := next; j < len(points); j++ {
			distance := world.Distance(world.Position{X: points[j].X, Y: points[j].Y}, position)
			if distance < bestDistance {
				bestDistance = distance
				end = j
			}
		}
		if end < 0 {
			return ends, fmt.Errorf("chest route is missing approach %d", i+1)
		}
		next = end + 1
		ends[i] = next
	}
	if ends[len(ends)-1] != len(points) {
		return ends, fmt.Errorf("chest route must end at chest six")
	}
	return ends, nil
}

func runKlaraChestRoute(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, window input.WindowInfo, ticks <-chan time.Time, start world.State, points []pathing.RoutePoint,
	chests [len(klaraChestPositions)]world.Position, ends [len(klaraChestPositions)]int, first int, atSecond bool, picked *[]world.Item,
) error {
	begin := 0
	refillKeys := false
	if first > 0 {
		begin = ends[first-1]
	}
	for i := first; i < len(ends); i++ {
		if err := verifyKlaraTeleportTrialState(start); err != nil {
			return err
		}
		// An operator can recover from a missed landing by moving within
		// interaction range of closed chest two before starting a new trial.
		if i != 1 || !atSecond {
			if err := runKlaraTeleportMovement(ctx, log, proc, probe, ctrl, window, ticks, start, points[begin:ends[i]], true, true, picked != nil); err != nil {
				return fmt.Errorf("approach chest %d: %w: %w", i+1, errKlaraHarvestTeleport, err)
			}
		}
		begin = ends[i]
		var drops []world.Item
		if err := runKlaraChestTrial(ctx, log, proc, probe, ctrl, ticks, i+1, chests[i], &drops); err != nil {
			return fmt.Errorf("open chest %d: %w", i+1, err)
		}
		if picked != nil {
			// Keep refilling after passing the low threshold during this harvest.
			state := world.FromSnapshot(probe.Snapshot())
			keys, known := klaraKeyCount(state)
			refillKeys = klaraKeyRefillActive(refillKeys, keys, known)
			for _, drop := range drops {
				if !refillKeys || drop.Code != "key" {
					continue
				}
				state := world.FromSnapshot(probe.Snapshot())
				keys, known := klaraKeyCount(state)
				if known && keys >= klaraKeyMax {
					refillKeys = false
					break
				}
				if world.Distance(state.Player.Position, drop.Position) > klaraLootReach {
					continue
				}
				if err := runKlaraLootPickup(ctx, log, proc, probe, ctrl, ticks, world.LowerKurast, drop, nil); err != nil {
					return fmt.Errorf("pick up keys at chest %d: %w", i+1, err)
				}
				if keys, known := klaraKeyCount(world.FromSnapshot(probe.Snapshot())); known && keys >= klaraKeyMax {
					refillKeys = false
					break
				}
			}
			if err := restoreKlaraHarvestKeySlots(ctx, log, ctrl, func() world.State {
				return world.FromSnapshot(probe.Snapshot())
			}); err != nil {
				return fmt.Errorf("restore key slots at chest %d: %w", i+1, err)
			}
			for _, drop := range drops {
				if drop.Type != "rune" || !collectHarvestItem(ctx, drop.Code) {
					continue
				}
				state := world.FromSnapshot(probe.Snapshot())
				if err := verifyKlaraTeleportTrialState(state); err != nil {
					return err
				}
				distance := world.Distance(state.Player.Position, drop.Position)
				if distance > klaraRuneHopReach {
					log.Warn("rune beyond bounded pickup approach", "code", drop.Code, "chest", i+1, "distance", distance)
					continue
				}
				if distance > klaraLootReach {
					// Reuse the harvest's guarded Teleport and arrival check for nearby drops.
					approach := []pathing.RoutePoint{{X: drop.Position.X, Y: drop.Position.Y}}
					if err := runKlaraTeleportMovement(ctx, log, proc, probe, ctrl, window, ticks, state, approach, true, true, true); err != nil {
						return fmt.Errorf("approach rune %s at chest %d: %w: %w", drop.Code, i+1, errKlaraHarvestTeleport, err)
					}
				}
				if err := runKlaraLootPickup(ctx, log, proc, probe, ctrl, ticks, world.LowerKurast, drop, picked); err != nil {
					return fmt.Errorf("pick up %s at chest %d: %w", drop.Code, i+1, err)
				}
			}
			for _, drop := range drops {
				if !klaraPersonalLoot(drop) {
					continue
				}
				state := world.FromSnapshot(probe.Snapshot())
				if err := verifyKlaraTeleportTrialState(state); err != nil {
					return err
				}
				if world.Distance(state.Player.Position, drop.Position) > klaraLootReach {
					continue
				}
				if err := runKlaraLootPickup(ctx, log, proc, probe, ctrl, ticks, world.LowerKurast, drop, picked); err != nil {
					return fmt.Errorf("pick up %s at chest %d: %w", drop.Code, i+1, err)
				}
			}
		}
		start = world.FromSnapshot(probe.Snapshot())
	}
	return nil
}
