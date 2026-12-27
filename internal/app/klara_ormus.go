package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/pathing"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

var errKlaraOrmusUnverified = errors.New("Ormus heal or dialog closure not verified")

type klaraOrmusStop struct {
	clicker         *pathing.EntityClicker
	projector       pathing.RelativeProjector
	approachStarted time.Time
	lastWalk        time.Time
	clickedAt       time.Time
	clickedPosition world.Position
	retried         bool
	hpBefore        uint32
	closeSent       bool
	done            bool
}

// tick temporarily owns input when the recorded town walk passes Ormus.
// It hands walking back after a verified heal, with one retry if Ormus moved.
func (h *klaraOrmusStop) tick(ctx context.Context, log *slog.Logger, ctrl *input.Controller, state world.State) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	const reach = 20
	if h.clickedAt.IsZero() {
		npc, ok := state.FindNPC(memory.DiagnosticOrmusNPCID)
		now := time.Now()
		if !h.approachStarted.IsZero() && now.Sub(h.approachStarted) >= 6*time.Second {
			return false, fmt.Errorf("%w: approach timed out", errKlaraOrmusUnverified)
		}
		if !ok {
			h.clicker.Reset()
			// A missing sample during an approach must not resume the town route.
			return !h.approachStarted.IsZero(), nil
		}
		distance := world.Distance(state.Player.Position, npc.Position)
		if h.approachStarted.IsZero() && distance > reach {
			return false, nil
		}
		const hoverReach = 4
		if distance > hoverReach {
			if h.approachStarted.IsZero() {
				h.approachStarted = now
			}
			if distance > reach {
				// Ormus can move across the acquisition boundary after we start.
				// Keep waiting within the original deadline instead of chasing off-route.
				return true, nil
			}
			if now.Sub(h.lastWalk) < 350*time.Millisecond {
				return true, nil
			}
			win, bound := ctrl.Window()
			x, y, projected := h.projector.Project(state.Player.Position, npc.Position, win)
			if !bound || !projected || x < 64 || x >= win.ClientWidth-64 || y < 64 || y >= win.ClientHeight-100 {
				return false, fmt.Errorf("%w: Ormus approach outside playable view", errKlaraOrmusUnverified)
			}
			h.clicker.Reset()
			if err := ctrl.ClickAtAfterMove(ctx, x, y, input.MouseMiddle, 150*time.Millisecond); err != nil {
				return false, fmt.Errorf("walk toward Ormus: %w", err)
			}
			h.lastWalk = now
			return true, nil
		}
		result, err := h.clicker.Tick(state, pathing.ClickTarget{
			UnitID: npc.UnitID, UnitType: world.HoverUnitTypeMonster, Name: "Ormus", Position: npc.Position,
		}, hoverReach)
		if err != nil {
			return false, fmt.Errorf("Ormus interaction: %w", err)
		}
		if result.Done {
			if result.Status != pathing.ClickHit {
				return false, fmt.Errorf("%w: hover search stopped: %s", errKlaraOrmusUnverified, result.Status)
			}
			h.hpBefore = state.Player.HP
			h.clickedAt = time.Now()
			h.clickedPosition = npc.Position
			log.Info("Ormus clicked", "unit_id", npc.UnitID, "life_before", h.hpBefore, "max_life", state.Player.MaxHP)
		}
		return true, nil
	}
	maximum := klaraTrialLifeMaximum(state.Player.MaxHP)
	if time.Since(h.clickedAt) > 5*time.Second {
		return false, fmt.Errorf("%w, life %d/%d", errKlaraOrmusUnverified, state.Player.HP, maximum)
	}
	healed := maximum > 0 && state.Player.HP >= maximum
	if !healed || (!h.closeSent && !state.UI.NPCInteractOpen && state.Player.HP <= h.hpBefore) {
		if !h.retried && !state.UI.NPCInteractOpen && time.Since(h.clickedAt) >= 2*time.Second {
			npc, ok := state.FindNPC(memory.DiagnosticOrmusNPCID)
			if ok && npc.Position != h.clickedPosition && world.Distance(state.Player.Position, npc.Position) <= reach {
				h.retried = true
				h.clickedAt = time.Time{}
				h.approachStarted = time.Time{}
				h.clicker.Reset()
				log.Info("Ormus moved before healing, reacquiring hover", "from", h.clickedPosition, "to", npc.Position)
			}
		}
		return true, nil
	}
	if state.UI.NPCInteractOpen {
		if !h.closeSent {
			if err := ctrl.PressKey("esc"); err != nil {
				return false, fmt.Errorf("close Ormus dialog: %w", err)
			}
			h.closeSent = true
		}
		return true, nil
	}
	if !h.closeSent && state.Player.HP <= h.hpBefore {
		// When Klara started at full life, a verified dialog is the evidence
		// that the interaction actually took place.
		return true, nil
	}
	h.done = true
	log.Info("Ormus stop verified full life", "life_before", h.hpBefore, "life_after", state.Player.HP)
	return false, nil
}
