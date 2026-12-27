package app

import (
	"context"
	"fmt"
	"log/slog"
	"math/bits"
	"path/filepath"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

type klaraKeyMoveTrialKey struct{}

// RunKlaraKeyMoveTrial verifies one key-stack move in Klara's open Kurast Docks inventory.
func RunKlaraKeyMoveTrial(ctx context.Context, log *slog.Logger, route string, cast bool) error {
	cells, configured, err := loadKlaraLootCells(filepath.Dir(route))
	if err != nil {
		return err
	}
	if !configured || cells.keys == 0 {
		return fmt.Errorf("key move requires reserved key cells")
	}
	ctx = context.WithValue(ctx, klaraKeyMoveTrialKey{}, cells)
	return RunKlaraTeleportTrial(ctx, log, route, "", "", "", "", 0, cast,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false)
}

func klaraKeyMoveInventory(state world.State, area world.AreaID) (klaraInventoryCells, error) {
	if !state.UI.InventoryOpen || state.UI.WaypointOpen || state.Player.HP == 0 {
		return 0, fmt.Errorf("key move requires an open inventory and a living character")
	}
	state.UI.InventoryOpen = false
	verify := func(state world.State) error { return verifyKlaraTrialIdentity(state, area) }
	if area == world.LowerKurast {
		verify = verifyKlaraTeleportTrialState
	}
	if err := verify(state); err != nil {
		return 0, err
	}
	return klaraOccupiedCells(state)
}

func runKlaraKeyMove(ctx context.Context, log *slog.Logger, ctrl *input.Controller, read func() world.State,
	state world.State, cells klaraLootCells, area world.AreaID, cast bool,
) error {
	occupied, err := klaraKeyMoveInventory(state, area)
	if err != nil {
		return err
	}
	empty := cells.keys &^ occupied
	if empty == 0 || len(state.ItemsByLocation(world.ItemLocationCursor)) != 0 {
		return fmt.Errorf("key move requires an empty reserved cell and an empty cursor")
	}
	source := klaraMisplacedKey(state, cells)
	if source.UnitID == 0 {
		return fmt.Errorf("no misplaced key stack found in the allowed loot cells")
	}
	return moveKlaraKeyStack(ctx, log, ctrl, read, source, cells.keys&^occupied, area, cast)
}

func klaraMisplacedKey(state world.State, cells klaraLootCells) world.Item {
	for _, item := range state.InventoryItems() {
		if item.Code == "key" && item.UnitID != 0 && item.Width == 1 && item.Height == 1 &&
			item.QuantityKnown && item.Quantity > 0 && klaraItemCells(item)&cells.loot != 0 {
			return item
		}
	}
	return world.Item{}
}

func moveKlaraKeyStack(ctx context.Context, log *slog.Logger, ctrl *input.Controller, read func() world.State,
	source world.Item, empty klaraInventoryCells, area world.AreaID, cast bool,
) error {
	destination := bits.TrailingZeros64(uint64(empty))
	targetCell := klaraInventoryCells(1) << destination
	log.Info("key move preflight passed", "source", klaraItemCells(source).coordinates(),
		"destination", targetCell.coordinates(), "quantity", source.Quantity, "input", cast)
	if !cast {
		return nil
	}
	// The standalone inventory uses the same 1920x1080 grid as the stash.
	if err := ctrl.ClickAtAfterMove(ctx, 1293+49*source.GridX, 578+49*source.GridY, input.MouseLeft, 150*time.Millisecond); err != nil {
		return fmt.Errorf("pick up misplaced keys: %w", err)
	}
	verify := func(onCursor bool) error {
		wait, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-wait.Done():
				return fmt.Errorf("key move could not verify stack placement (expected on cursor: %t): %w", onCursor, wait.Err())
			case <-ticker.C:
			}
			current := read()
			occupied, err := klaraKeyMoveInventory(current, area)
			if err != nil {
				return err
			}
			cursor := current.ItemsByLocation(world.ItemLocationCursor)
			if onCursor {
				if occupied&targetCell != 0 {
					return fmt.Errorf("reserved cell became occupied during key move")
				}
				if len(cursor) == 1 && cursor[0].UnitID == source.UnitID && cursor[0].Code == "key" {
					return nil
				}
				continue
			}
			for _, item := range current.InventoryItems() {
				if len(cursor) == 0 && item.UnitID == source.UnitID && item.Code == source.Code &&
					item.QuantityKnown && item.Quantity == source.Quantity && klaraItemCells(item) == targetCell {
					return nil
				}
			}
		}
	}
	if err := verify(true); err != nil {
		return err
	}
	if err := ctrl.ClickAtAfterMove(ctx, 1293+49*(destination%10), 578+49*(destination/10), input.MouseLeft, 150*time.Millisecond); err != nil {
		return fmt.Errorf("place keys in reserved cell: %w", err)
	}
	if err := verify(false); err != nil {
		return err
	}
	log.Info("key stack move verified", "destination", targetCell.coordinates(), "quantity", source.Quantity)
	return nil
}

func restoreKlaraHarvestKeySlots(ctx context.Context, log *slog.Logger, ctrl *input.Controller, read func() world.State) error {
	cells, configured := ctx.Value(klaraLootCellsKey{}).(klaraLootCells)
	if !configured || cells.keys == 0 {
		return nil
	}
	state := read()
	occupied, err := klaraOccupiedCells(state)
	if err != nil {
		return err
	}
	if cells.keys&^occupied == 0 || klaraMisplacedKey(state, cells).UnitID == 0 {
		return nil
	}
	if err := verifyKlaraTeleportTrialState(state); err != nil {
		return err
	}
	waitInventory := func(open bool) (world.State, error) {
		if err := ctx.Err(); err != nil {
			return world.State{}, err
		}
		if err := ctrl.PressKey("i"); err != nil {
			return world.State{}, err
		}
		wait, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-wait.Done():
				return world.State{}, fmt.Errorf("inventory toggle was not verified: %w", wait.Err())
			case <-ticker.C:
			}
			fresh := read()
			if fresh.UI.InventoryOpen == open {
				return fresh, nil
			}
		}
	}
	state, err = waitInventory(true)
	if err != nil {
		return err
	}
	// Each verified move fills one reserved cell. Stop if there is no eligible
	// stack to move, and let the pickup guard protect the remaining empty cells.
	for range bits.OnesCount64(uint64(cells.keys)) {
		occupied, err = klaraKeyMoveInventory(state, world.LowerKurast)
		if err != nil {
			return err
		}
		if cells.keys&^occupied == 0 || klaraMisplacedKey(state, cells).UnitID == 0 {
			break
		}
		if err := runKlaraKeyMove(ctx, log, ctrl, read, state, cells, world.LowerKurast, true); err != nil {
			return err
		}
		state = read()
	}
	state, err = waitInventory(false)
	if err != nil {
		return err
	}
	return verifyKlaraTeleportTrialState(state)
}
