package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/process"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func klaraDepositReader(proc *process.Service, probe *memory.ProbeReader, ctrl *input.Controller,
	cast bool, code string,
) func() (world.State, uint32, error) {
	return func() (world.State, uint32, error) {
		if proc.Poll().State != process.StateAttached || (cast && !ctrl.Foreground()) {
			return world.State{}, 0, fmt.Errorf("rune deposit lost the Diablo process or focus")
		}
		raw := probe.Snapshot()
		state := world.FromSnapshot(raw)
		id := state.Identity
		if !state.Valid || state.Phase != world.GamePhaseInGame || state.Area.ID != world.KurastDocks ||
			!id.Valid || !strings.EqualFold(id.CharacterName, "Klara") || !id.DifficultyKnown ||
			id.Difficulty != offlineHellDifficultyValue || !id.MapSeedKnown || id.MapSeed != klaraLowerKurastMapSeed ||
			!state.UI.StashOpen || !state.UI.InventoryOpen || state.UI.QuitMenuOpen ||
			len(state.ItemsByLocation(world.ItemLocationCursor)) != 0 {
			return world.State{}, 0, fmt.Errorf("rune deposit requires Klara's open stash and empty cursor in Kurast Docks on Hell")
		}
		tab, err := probe.InspectCollectionTab(raw)
		if err != nil || tab != string(world.StorageTabRunes) {
			return world.State{}, 0, fmt.Errorf("rune deposit could not verify the active Runes tab")
		}
		counts, err := probe.InspectCollectionCounts(raw)
		if err != nil {
			return world.State{}, 0, fmt.Errorf("rune deposit count: %w", err)
		}
		for _, count := range counts {
			if world.LookupItemCode(count.TxtFileNo) == code {
				return state, count.Count, nil
			}
		}
		// A complete, stable collection can omit empty rune slots. A first
		// deposit still requires the new count and inventory removal to agree.
		return state, 0, nil
	}
}

func runKlaraOpenStashRuneTrial(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, cast bool, code string,
) error {
	if code == "rin" || code == "amu" || code == "cm1" {
		state := world.FromSnapshot(probe.Snapshot())
		var target world.Item
		for _, item := range state.InventoryItems() {
			if !klaraPersonalLoot(item) || item.Code != code || item.GridX != 3 || item.GridY != 3 {
				continue
			}
			if target.UnitID != 0 {
				return fmt.Errorf("Personal stash item trial found multiple items in the pickup cell")
			}
			target = item
		}
		if target.UnitID == 0 || !state.UI.StashOpen {
			return fmt.Errorf("Personal stash item trial requires an open stash and the item in pickup cell (3, 3)")
		}
		if !cast {
			log.Info("Personal stash item deposit preflight passed", "unit_id", target.UnitID)
			return nil
		}
		return depositKlaraPersonalLoot(ctx, log, proc, probe, ctrl, ticks, []world.Item{target})
	}
	read := klaraDepositReader(proc, probe, ctrl, cast, code)
	state, count, err := read()
	if err != nil {
		return err
	}
	var target world.Item
	for _, item := range state.InventoryItems() {
		if item.Type != "rune" || item.Code != code {
			continue
		}
		if target.UnitID != 0 {
			return fmt.Errorf("trial requires exactly one inventory rune matching %s", code)
		}
		target = item
	}
	if target.UnitID == 0 {
		return fmt.Errorf("trial found no inventory rune matching %s", code)
	}
	log.Info("rune deposit preflight passed", "code", code, "input", cast, "unit_id", target.UnitID, "stored", count)
	if !cast {
		return nil
	}
	return depositKlaraRune(ctx, log, ctrl, ticks, read, target, count)
}

func runKlaraAmnDepositTrial(parent context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, cast bool,
) error {
	read := klaraDepositReader(proc, probe, ctrl, cast, "r11")
	before, count, err := read()
	if err != nil {
		return err
	}
	var target world.Item
	for _, item := range before.InventoryItems() {
		if item.Code == "r11" && item.GridX == 3 && item.GridY == 3 && item.Width == 1 && item.Height == 1 {
			target = item
			break
		}
	}
	if count != 25 || target.UnitID == 0 {
		return fmt.Errorf("Amn deposit requires 25 stored Amn and a single-cell Amn in inventory cell (3, 3)")
	}
	log.Info("Amn deposit preflight passed", "input", cast, "unit_id", target.UnitID, "stored", count)
	if !cast {
		return nil
	}
	return depositKlaraRune(parent, log, ctrl, ticks, read, target, count)
}

func runKlaraHarvestDeposits(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, collected []world.Item,
) error {
	for _, previous := range collected {
		read := klaraDepositReader(proc, probe, ctrl, true, previous.Code)
		state, count, err := read()
		if err != nil {
			return err
		}
		// Restart can assign new unit IDs. Rebind by rune code and the
		// inventory cell confirmed at pickup, then use the fresh unit ID.
		var target world.Item
		for _, item := range state.InventoryItems() {
			if item.Type == "rune" && item.Code == previous.Code && item.GridX == previous.GridX && item.GridY == previous.GridY {
				if target.UnitID != 0 {
					return fmt.Errorf("multiple matching units for harvested rune %s", previous.Code)
				}
				target = item
			}
		}
		if target.UnitID == 0 {
			return fmt.Errorf("harvested rune %s missing from inventory cell (%d, %d)", previous.Code, previous.GridX, previous.GridY)
		}
		if err := depositKlaraRune(ctx, log, ctrl, ticks, read, target, count); err != nil {
			return fmt.Errorf("deposit harvested rune %s: %w", target.Code, err)
		}
	}
	log.Info("harvest rune deposits completed", "runes", len(collected))
	return nil
}

func depositKlaraRune(parent context.Context, log *slog.Logger, ctrl *input.Controller, ticks <-chan time.Time,
	read func() (world.State, uint32, error), target world.Item, count uint32,
) error {
	if count >= 99 || target.Width != 1 || target.Height != 1 ||
		target.GridX < 0 || target.GridX >= 10 || target.GridY < 0 || target.GridY >= 4 {
		return fmt.Errorf("rune deposit has no verified capacity or calibrated inventory cell")
	}
	// Fullscreen stash inventory has 49-pixel cells and a first center
	// at (1293, 578), placing the verified (3, 3) cell at (1440, 725).
	x, y := 1293+49*target.GridX, 578+49*target.GridY
	if err := parent.Err(); err != nil {
		return err
	}
	if err := ctrl.MoveTo(x, y); err != nil {
		return fmt.Errorf("aim at inventory rune: %w", err)
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(150 * time.Millisecond):
	}
	ready, freshCount, err := read()
	if err != nil {
		return err
	}
	if freshCount != count || !klaraRuneInCell(ready, target) {
		return fmt.Errorf("rune deposit target or count changed before the click")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ctrl.ClickWithModifier("ctrl", input.MouseLeft); err != nil {
		return fmt.Errorf("deposit rune: %w", err)
	}
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("rune deposit result unconfirmed: %w", ctx.Err())
		case <-ticks:
		}
		after, stored, err := read()
		// The successful click can change the count between two memory reads.
		// Resample within the original deadline without issuing another click.
		if errors.Is(err, memory.ErrCollectionInspectionUnstable) {
			continue
		}
		if err != nil {
			return err
		}
		if stored == count+1 && !klaraRuneInCell(after, target) {
			for _, item := range after.Items {
				if item.UnitID == target.UnitID && item.Location == world.ItemLocationInventory {
					return fmt.Errorf("stored count increased while the selected rune remained in inventory")
				}
			}
			log.Info("rune deposit verified", "code", target.Code, "unit_id", target.UnitID, "before", count, "after", stored)
			if result := harvestResult(ctx); result != nil {
				result.Deposits = append(result.Deposits, target.Name)
			}
			return nil
		}
		if stored != count && stored != count+1 {
			return fmt.Errorf("rune deposit count changed unexpectedly from %d to %d", count, stored)
		}
	}
}

func klaraRuneInCell(state world.State, target world.Item) bool {
	for _, item := range state.InventoryItems() {
		if item.UnitID == target.UnitID && item.Code == target.Code && item.GridX == target.GridX && item.GridY == target.GridY {
			return true
		}
	}
	return false
}

func klaraPersonalLoot(item world.Item) bool {
	// Ring and Amulet are the `rin` and `amu` rows in the local CASC misc.txt.
	// Small Charm and Grand Charm are the `cm1` and `cm3` rows in the same catalog.
	return ((item.Code == "rin" || item.Code == "amu") && item.Quality == world.ItemQualityRare) ||
		((item.Code == "cm1" || item.Code == "cm3") && (item.Quality == world.ItemQualityMagic || item.Quality == world.ItemQualityUnique))
}

func depositKlaraPersonalLoot(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, items []world.Item,
) error {
	read := func() (world.State, string, error) {
		if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
			return world.State{}, "", fmt.Errorf("Personal stash deposit lost Diablo focus or process")
		}
		raw := probe.Snapshot()
		state := world.FromSnapshot(raw)
		if !state.UI.StashOpen || !state.UI.InventoryOpen || state.UI.WaypointOpen ||
			len(state.ItemsByLocation(world.ItemLocationCursor)) != 0 {
			return world.State{}, "", fmt.Errorf("Personal stash deposit requires the open stash and an empty cursor")
		}
		identityState := state
		identityState.UI.StashOpen = false
		identityState.UI.InventoryOpen = false
		if err := verifyKlaraTrialIdentity(identityState, world.KurastDocks); err != nil {
			return world.State{}, "", err
		}
		tab, err := probe.InspectStashDestination(raw)
		return state, tab, err
	}
	_, tab, err := read()
	if err != nil {
		return err
	}
	if tab != "personal" {
		// The Personal tab is the first tab in the calibrated 1920×1080 stash.
		if err := ctrl.ClickAtAfterMove(ctx, 208, 193, input.MouseLeft, 150*time.Millisecond); err != nil {
			return fmt.Errorf("select Personal tab: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	for _, itemAtPickup := range items {
		state, tab, err := read()
		if err != nil || tab != "personal" {
			return fmt.Errorf("Personal stash deposit could not verify the Personal tab")
		}
		var target world.Item
		for _, item := range state.InventoryItems() {
			// The session restart may reassign unit IDs. Rebind at the pickup cell.
			if klaraPersonalLoot(item) && item.Code == itemAtPickup.Code && item.Quality == itemAtPickup.Quality && item.GridX == itemAtPickup.GridX && item.GridY == itemAtPickup.GridY {
				if target.UnitID != 0 {
					return fmt.Errorf("multiple matching items reported in one inventory cell")
				}
				target = item
			}
		}
		if target.UnitID == 0 || target.Width != itemAtPickup.Width || target.Height != itemAtPickup.Height || klaraItemCells(target) == 0 {
			return fmt.Errorf("Personal stash item missing from verified inventory cell (%d, %d)", itemAtPickup.GridX, itemAtPickup.GridY)
		}
		if err := ctrl.MoveTo(1293+49*target.GridX, 578+49*target.GridY); err != nil {
			return fmt.Errorf("aim at inventory item: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		ready, tab, err := read()
		if err != nil || tab != "personal" || !klaraRuneInCell(ready, target) {
			return fmt.Errorf("item or Personal tab changed before deposit")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := ctrl.ClickWithModifier("ctrl", input.MouseLeft); err != nil {
			return fmt.Errorf("deposit Personal stash item: %w", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticks:
			}
			after, tab, err := read()
			if err != nil || tab != "personal" {
				return fmt.Errorf("lost Personal tab verification after Personal stash deposit")
			}
			deposited := false
			for _, item := range after.ItemsByLocation(world.ItemLocationStash) {
				if item.UnitID == target.UnitID && item.PlayerOwned && item.Code == target.Code && item.Quality == target.Quality && klaraPersonalLoot(item) {
					log.Info("item deposit verified in Personal", "code", item.Code, "unit_id", item.UnitID, "x", item.GridX, "y", item.GridY)
					deposited = true
					break
				}
			}
			if deposited {
				break
			}
			if !time.Now().Before(deadline) {
				return fmt.Errorf("Personal stash item transfer to Personal unconfirmed; the tab may be full")
			}
		}
	}
	return nil
}
