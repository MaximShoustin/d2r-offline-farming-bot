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

func runKlaraTownTrial(parent context.Context, log *slog.Logger, route town.SystemEgressRoute, destination pathing.Route,
	proc *process.Service, probe *memory.ProbeReader, ctrl *input.Controller, ticks <-chan time.Time, initial memory.Snapshot, cast, requireFullLife, healOnly bool,
) error {
	start := world.FromSnapshot(initial)
	points := make([]world.Position, len(route.Points))
	for i, point := range route.Points {
		points[i] = world.Position{X: point.X, Y: point.Y}
	}
	if err := verifyKlaraTrialIdentity(start, world.KurastDocks); err != nil {
		return err
	}
	if start.UI.WaypointOpen || world.Distance(start.Player.Position, points[0]) > 5 {
		return fmt.Errorf("town trial requires Klara at the Kurast Docks spawn with the waypoint panel closed")
	}
	log.Info("town trial preflight passed", "input", cast, "points", len(points), "start", start.Player.Position)
	if !cast {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	cfg := pathing.DefaultConfig()
	cfg.Projection.TileWidth *= 1.5
	cfg.Projection.TileHeight *= 1.5
	cfg.TownWalk.ArrivalDistance = route.Contract.ArrivalToleranceTiles
	walker := pathing.NewAreaTownRouteWalker(log, &townTrialMouseMove{Controller: ctrl, ctx: ctx}, cfg, world.KurastDocks, points)
	waypoint := pathing.NewWaypointActions(log, ctrl, cfg)
	healer := klaraOrmusStop{clicker: pathing.NewEntityClicker(log, ctrl, cfg.Projector(), cfg.Click), projector: cfg.Projector()}

	const (
		walking = iota
		openingWaypoint
		selectingDestination
		confirmingArrival
	)
	stage := walking
	needsHeal := requireFullLife && klaraNeedsTownHeal(initial)
	if healOnly && !needsHeal {
		log.Info("Ormus trial already at full life", "life", start.Player.HP)
		return nil
	}
	var destinationDeadline time.Time
	anchors := route.Contract.LayoutFingerprint
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("town trial did not finish: %w", ctx.Err())
		case <-ticks:
		}
		if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
			return fmt.Errorf("town trial lost Diablo focus or process")
		}
		raw := probe.Snapshot()
		state := world.FromSnapshot(raw)
		if stage == confirmingArrival {
			if time.Now().After(destinationDeadline) {
				return fmt.Errorf("town trial did not confirm arrival in Lower Kurast")
			}
			if !state.Valid || state.Phase == world.GamePhaseLoading || state.Area.ID == world.KurastDocks {
				continue
			}
			if state.Area.ID == world.LowerKurast && !state.Identity.Valid {
				continue
			}
			if err := verifyKlaraTrialIdentity(state, world.LowerKurast); err != nil {
				return err
			}
			layout, err := pathing.BuildLayoutFingerprint(state)
			if err != nil {
				return err
			}
			if err := pathing.ValidateRoutePrecheck(destination, pathing.RoutePrecheckInput{
				World: state, Identity: state.Identity, GameVersion: route.Contract.GameVersion, Layout: layout,
			}); err != nil {
				return fmt.Errorf("town trial Lower Kurast arrival: %w", err)
			}
			log.Info("town trial Lower Kurast arrival confirmed", "position", state.Player.Position)
			markKlaraProgress(parent)
			return nil
		}
		check := state
		if !healer.clickedAt.IsZero() && !healer.done {
			// Only the dialog resulting from the verified Ormus click may open here.
			check.UI.NPCInteractOpen = false
		}
		if err := verifyKlaraTrialIdentity(check, world.KurastDocks); err != nil {
			return err
		}
		if stage != selectingDestination && state.UI.WaypointOpen {
			return fmt.Errorf("town trial waypoint panel opened unexpectedly")
		}
		switch stage {
		case walking:
			if requireFullLife && klaraNeedsTownHeal(raw) {
				needsHeal = true
			}
			if needsHeal && !healer.done {
				busy, err := healer.tick(ctx, log, ctrl, state)
				if err != nil {
					return err
				}
				if busy {
					continue
				}
				if healOnly && healer.done {
					return nil
				}
			}
			if walker.CurrentRoutePointIndex() >= *route.Contract.LayoutProofPointIndex {
				layout, err := pathing.BuildLayoutFingerprint(state)
				if err != nil {
					return fmt.Errorf("town trial layout at proof point: %w", err)
				}
				if err := pathing.MatchSystemEgressLayout(layout, anchors.Version, anchors.AreaID, anchors.AnchorCount, anchors.Hash, anchors.Anchors); err != nil {
					return fmt.Errorf("town trial layout mismatch: %w", err)
				}
			}
			point := walker.CurrentRoutePointIndex()
			result := walker.TickRoute(ctx, state)
			if walker.CurrentRoutePointIndex() > point {
				markKlaraProgress(parent)
			}
			if result.Done {
				if result.Status != pathing.TownWalkArrived {
					return fmt.Errorf("town trial walk stopped: %s (%s)", result.Status, result.Reason)
				}
				if needsHeal && !healer.done {
					return fmt.Errorf("harvest stopped in town because the recorded route did not reach Ormus")
				}
				log.Info("town trial arrived at Kurast Docks waypoint", "position", state.Player.Position)
				stage = openingWaypoint
			}
		case openingWaypoint:
			obj, ok := state.NearestObject(world.ObjectKindWaypoint)
			if !ok || world.Distance(obj.Position, world.Position{X: 5159, Y: 5049}) > 2 {
				return fmt.Errorf("town trial could not verify the recorded Kurast Docks waypoint")
			}
			result := waypoint.TickTownWaypoint(ctx, state)
			if result.Done {
				if result.Status != pathing.WaypointActionClicked {
					return fmt.Errorf("town trial waypoint open stopped: %s (%s)", result.Status, result.Reason)
				}
				stage = selectingDestination
			}
		case selectingDestination:
			if maximum := klaraTrialLifeMaximum(state.Player.MaxHP); requireFullLife && (maximum == 0 || state.Player.HP < maximum) {
				return fmt.Errorf("harvest waypoint requires full life, observed %d/%d", state.Player.HP, maximum)
			}
			result := waypoint.SelectWaypointTarget(ctx, state, pathing.WaypointTargetLowerKurast, time.Now())
			if result.Done {
				if result.Status != pathing.WaypointActionClicked {
					return fmt.Errorf("town trial destination selection stopped: %s (%s)", result.Status, result.Reason)
				}
				destinationDeadline = time.Now().Add(12 * time.Second)
				stage = confirmingArrival
			}
		}
	}
}

func klaraNeedsTownHeal(snap memory.Snapshot) bool {
	return snap.MaxHP == 0 || snap.HP < klaraTrialLifeMaximum(snap.MaxHP)
}

func klaraTrialLifeMaximum(readMaximum uint32) uint32 {
	if readMaximum == 0 {
		return 0
	}
	// Klara's current trial loadout has a confirmed full life of 820. The
	// stat list can underreport it, especially before the probe observes full life.
	return max(readMaximum, 820)
}

// townTrialMouseMove maps the walker's move-and-key pair to one positioned
// middle click, matching Klara's existing Force Move binding.
type townTrialMouseMove struct {
	*input.Controller
	ctx  context.Context
	x, y int
}

func (m *townTrialMouseMove) MoveTo(x, y int) error {
	m.x, m.y = x, y
	return nil
}

func (m *townTrialMouseMove) PressKey(string) error {
	return m.ClickAtAfterMove(m.ctx, m.x, m.y, input.MouseMiddle, 150*time.Millisecond)
}
