package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/process"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func runKlaraRestartTrial(parent context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, window input.WindowInfo, ticks <-chan time.Time, before world.State, cast, recovery, exitOnly bool,
) error {
	ref := filepath.Join("configs", "ui")
	if root, ok := parent.Value(harvestRootKey{}).(string); ok {
		ref = filepath.Join(root, ref)
	}
	offline := screenAnchor{name: "offline_selected", path: filepath.Join(ref, "offline-tab-selected.png"), rect: image.Rect(1148, 24, 1256, 48), maxMeanDifference: 0.045}
	klara := screenAnchor{
		name: "selected_klara", path: filepath.Join(ref, "characters", "klara-selected.png"), rect: phase16CharacterAnchorRect,
		comparisonRegion: characterNameAnchorRegion, maxMeanDifference: characterNameAnchorMaxDifference,
		brightThreshold: characterNameAnchorBrightThreshold, brightShiftRadius: characterNameAnchorShiftRadius,
		requireSelectedBorder: true,
	}
	play := screenAnchor{name: "active_play", path: filepath.Join(ref, "character-play.png"), rect: image.Rect(538, 624, 741, 671)}
	dialog := screenAnchor{name: "difficulty_dialog", path: filepath.Join(ref, "difficulty-dialog.png"), rect: image.Rect(550, 245, 730, 420)}
	for _, anchor := range []screenAnchor{offline, klara, play, dialog} {
		if !validPNGSize(anchor.path, anchor.rect.Size()) {
			return fmt.Errorf("restart trial missing or invalid %s reference: %s", anchor.name, anchor.path)
		}
	}
	log.Info("restart trial preflight passed", "input", cast, "position", before.Player.Position)
	if !cast {
		return nil
	}

	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()
	wait := func(label string, accept func(world.State) (bool, error)) error {
		stage, stop := context.WithTimeout(ctx, 15*time.Second)
		defer stop()
		for {
			select {
			case <-stage.Done():
				return fmt.Errorf("restart trial waiting for %s: %w", label, stage.Err())
			case <-ticks:
			}
			if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
				return fmt.Errorf("restart trial lost Diablo focus or process while waiting for %s", label)
			}
			ok, err := accept(world.FromSnapshot(probe.Snapshot()))
			if err != nil || ok {
				return err
			}
		}
	}
	click := func(label string, x, y int) error {
		if err := ctrl.ClickAtAfterMove(ctx, x, y, input.MouseLeft, 150*time.Millisecond); err != nil {
			return fmt.Errorf("restart trial %s: %w", label, err)
		}
		log.Info("restart trial clicked", "control", label)
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !ctrl.Foreground() || !ctrl.Status().Enabled || proc.Poll().State != process.StateAttached {
		return fmt.Errorf("restart trial requires enabled input and Diablo in the foreground")
	}
	if before.Phase != world.GamePhaseMenu {
		inTown := before.Area.ID == world.KurastDocks
		if inTown {
			check := before
			check.UI.StashOpen = false
			check.UI.InventoryOpen = false
			check.UI.QuitMenuOpen = false
			if recovery {
				check.UI.NPCInteractOpen = false
			}
			if err := verifyKlaraTrialIdentity(check, world.KurastDocks); err != nil {
				return err
			}
			if before.Player.HP == 0 || len(before.ItemsByLocation(world.ItemLocationCursor)) != 0 ||
				(!recovery && before.UI.WaypointOpen) {
				return fmt.Errorf("town restart requires a living character and an empty cursor")
			}
			if before.UI.StashOpen || before.UI.InventoryOpen ||
				(recovery && (before.UI.WaypointOpen || before.UI.NPCInteractOpen)) {
				if before.UI.QuitMenuOpen {
					return fmt.Errorf("town restart found conflicting panels")
				}
				if err := ctrl.PressKey("esc"); err != nil {
					return fmt.Errorf("town restart close panel: %w", err)
				}
				if err := wait("town panel closed", func(state world.State) (bool, error) {
					return state.Player.HP > 0 && verifyKlaraTrialIdentity(state, world.KurastDocks) == nil && !state.UI.WaypointOpen, nil
				}); err != nil {
					return err
				}
			}
		}
		if !before.UI.QuitMenuOpen {
			if err := ctrl.PressKey("esc"); err != nil {
				return fmt.Errorf("restart trial open pause menu: %w", err)
			}
		}
		if err := wait("pause menu", func(state world.State) (bool, error) {
			open := state.UI.QuitMenuOpen
			state.UI.QuitMenuOpen = false
			if recovery && !inTown {
				if state.Player.HP == 0 {
					return false, fmt.Errorf("harvest recovery stopped because Klara has no verified life")
				}
				if err := verifyKlaraTrialIdentity(state, world.LowerKurast); err != nil {
					return false, err
				}
				return open && !state.UI.WaypointOpen, nil
			}
			if before.Area.ID == world.KurastDocks {
				if err := verifyKlaraTrialIdentity(state, world.KurastDocks); err != nil {
					return false, err
				}
				if state.UI.WaypointOpen || state.Player.HP == 0 {
					return false, fmt.Errorf("town restart lost its verified town state")
				}
			} else if err := verifyKlaraTeleportTrialState(state); err != nil {
				return false, err
			}
			if world.Distance(state.Player.Position, before.Player.Position) > 2 {
				return false, fmt.Errorf("restart trial character moved before Save and Exit")
			}
			return open, nil
		}); err != nil {
			return err
		}
		if err := click("Save and Exit", 960, 475); err != nil {
			return err
		}
	}
	verifyScreen := func(competing screenAnchor, anchors ...screenAnchor) func(world.State) (bool, error) {
		return func(state world.State) (bool, error) {
			if state.Valid || state.Phase != world.GamePhaseMenu {
				return false, nil
			}
			frame, err := captureOfflineFrontend(ctrl, window)
			if err != nil {
				return false, err
			}
			if _, err = matchOfflineAnchorCapture(frame, &competing, anchors[0]); err == nil && len(anchors) > 1 {
				_, err = matchOfflineAnchorCapture(frame, nil, anchors[1:]...)
			}
			var mismatch *screenAnchorMismatchError
			if errors.As(err, &mismatch) {
				return false, nil
			}
			return err == nil, err
		}
	}
	if err := wait("Offline screen with Klara selected", verifyScreen(dialog, play, offline, klara)); err != nil {
		return err
	}
	if exitOnly {
		log.Info("harvest failure recovery verified Save and Exit at the offline character screen")
		return nil
	}
	if err := click("Play", 960, 970); err != nil {
		return err
	}
	if err := wait("difficulty dialog", verifyScreen(play, dialog)); err != nil {
		return err
	}
	if err := click("Hell", 960, 585); err != nil {
		return err
	}
	start := &offlineStartMachine{stage: offlineStartAwaitGame, character: "Klara", expectedClass: world.CharacterClassSorceress, verifyClass: true}
	if err := wait("Klara on Hell in Kurast Docks", func(state world.State) (bool, error) {
		if !state.Valid || state.Phase == world.GamePhaseLoading {
			return false, nil
		}
		_, done, err := start.tick(time.Now(), state)
		if done && world.Distance(state.Player.Position, world.Position{X: 5118, Y: 5168}) > 5 {
			return false, fmt.Errorf("restart trial verified game but did not arrive at the expected Kurast Docks spawn")
		}
		return done, err
	}); err != nil {
		return err
	}
	log.Info("restart trial verified Klara on Hell at the Kurast Docks spawn", "map_seed", klaraLowerKurastMapSeed)
	return nil
}
