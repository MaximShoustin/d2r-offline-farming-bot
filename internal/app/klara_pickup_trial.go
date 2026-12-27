package app

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"sort"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/pathing"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/process"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func runKlaraAmnPickupTrial(parent context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, start world.State, cast bool,
) error {
	chest, ok := klaraTrialChestAt(start, klaraChestPositions[5])
	if !ok || chest.Mode != 2 || world.Distance(start.Player.Position, chest.Position) > 7 {
		return fmt.Errorf("pickup trial requires Klara beside open chest six")
	}
	// The live chest-six drop identified this position and code. The local
	// CASC misc.txt row with code r11 identifies it as Amn Rune.
	position := world.Position{X: 5904, Y: 2816}
	var runeItem world.Item
	for _, item := range start.GroundItems() {
		if item.Type == "rune" && item.Code == "r11" && item.Position == position {
			if runeItem.UnitID != 0 {
				return fmt.Errorf("pickup trial found multiple Amn Runes at the recorded position")
			}
			runeItem = item
		}
	}
	const maxDistance = 7
	if runeItem.UnitID == 0 || world.Distance(start.Player.Position, position) > maxDistance {
		return fmt.Errorf("pickup trial requires the recorded ground Amn Rune within %d tiles", maxDistance)
	}
	log.Info("Amn pickup preflight passed", "input", cast, "unit_id", runeItem.UnitID, "position", position)
	if !cast {
		return nil
	}
	return runKlaraLootPickup(parent, log, proc, probe, ctrl, ticks, world.LowerKurast, runeItem, nil)
}

func runKlaraDocksPickup(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, state world.State, code string, cast bool,
) error {
	if err := verifyKlaraDocksPickup(state); err != nil {
		return err
	}
	var target world.Item
	nearest := 0.0
	for _, item := range state.GroundItems() {
		if item.Code != code || (item.Type != "rune" && !klaraPersonalLoot(item)) {
			continue
		}
		distance := world.Distance(state.Player.Position, item.Position)
		if distance > 7 {
			if nearest == 0 || distance < nearest {
				nearest = distance
			}
			continue
		}
		if target.UnitID != 0 {
			return fmt.Errorf("Docks pickup requires exactly one nearby ground item matching %s", code)
		}
		target = item
	}
	if target.UnitID == 0 {
		if nearest > 0 {
			return fmt.Errorf("Docks pickup found the nearest ground item %s %.1f tiles away; interaction range is seven tiles", code, nearest)
		}
		return fmt.Errorf("Docks pickup found no matching %s within seven tiles", code)
	}
	log.Info("Docks pickup preflight passed", "input", cast, "name", target.Name, "code", target.Code, "unit_id", target.UnitID, "position", target.Position)
	if !cast {
		return nil
	}
	return runKlaraLootPickup(ctx, log, proc, probe, ctrl, ticks, world.KurastDocks, target, nil)
}

func verifyKlaraDocksPickup(state world.State) error {
	if err := verifyKlaraTrialIdentity(state, world.KurastDocks); err != nil {
		return err
	}
	if state.UI.WaypointOpen || state.Player.HP == 0 || len(state.ItemsByLocation(world.ItemLocationCursor)) != 0 {
		return fmt.Errorf("Docks pickup requires a living Klara with all panels closed and an empty cursor")
	}
	return nil
}

const (
	klaraKeyLow       = 12
	klaraKeyMax       = 36
	klaraLootReach    = 7
	klaraRuneHopReach = 20
)

func klaraKeyCount(state world.State) (int, bool) {
	if !state.Valid {
		return 0, false
	}
	for _, item := range state.InventoryItems() {
		if item.Code == "key" && !item.QuantityKnown {
			return 0, false
		}
	}
	return state.InventoryQuantityByCode("key"), true
}

func klaraKeyPickupFits(keys int, known bool, drop world.Item) bool {
	return known && drop.QuantityKnown && drop.Quantity > 0 && drop.Quantity <= klaraKeyMax-keys
}

func klaraKeyRefillActive(active bool, keys int, known bool) bool {
	if !known {
		return active
	}
	return keys < klaraKeyLow || (active && keys < klaraKeyMax)
}

func runKlaraLootPickup(parent context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, ticks <-chan time.Time, area world.AreaID, runeItem world.Item, picked *[]world.Item,
) error {
	position := runeItem.Position
	keyPickup := runeItem.Code == "key"
	keysBefore := 0
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	cfg := pathing.DefaultConfig()
	cfg.Projection.TileWidth *= 1.5
	cfg.Projection.TileHeight *= 1.5
	var candidates []image.Point
	next := 0
	aimed := false
	showItemsTapped := false
	clicked := false
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("rune pickup timed out waiting for ground-to-inventory confirmation: %w", ctx.Err())
		case <-ticks:
		}
		if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
			return fmt.Errorf("rune pickup lost Diablo focus or process")
		}
		state := world.FromSnapshot(probe.Snapshot())
		verify := verifyKlaraTeleportTrialState
		if area == world.KurastDocks {
			verify = verifyKlaraDocksPickup
		}
		if err := verify(state); err != nil {
			return err
		}
		var current world.Item
		for _, item := range state.Items {
			if item.UnitID == runeItem.UnitID && item.Code == runeItem.Code {
				current = item
				break
			}
		}
		if clicked {
			if keyPickup {
				count, known := klaraKeyCount(state)
				// The picked-up unit can disappear when its quantity merges into a stack.
				if known && count > klaraKeyMax {
					return fmt.Errorf("key pickup exceeded the inventory limit of %d", klaraKeyMax)
				}
				if known && current.Location != world.ItemLocationGround && count > keysBefore {
					log.Info("key pickup verified in inventory", "unit_id", runeItem.UnitID, "before", keysBefore, "after", count)
					markKlaraProgress(parent)
					if result := harvestResult(ctx); result != nil {
						result.Keys += count - keysBefore
					}
					return nil
				}
				continue
			}
			// A disappeared ground unit is insufficient evidence of pickup.
			if current.Location == world.ItemLocationInventory && current.PlayerOwned {
				if allowed, ok := ctx.Value(klaraLootCellsKey{}).(klaraLootCells); ok {
					if cells := klaraItemCells(current); cells == 0 || cells&^allowed.loot != 0 {
						return fmt.Errorf("pickup landed outside the allowed inventory cells")
					}
				}
				if picked != nil {
					*picked = append(*picked, current)
				}
				message := "rune pickup verified in inventory"
				if klaraPersonalLoot(current) {
					message = "Personal stash item pickup verified in inventory"
					if result := harvestResult(ctx); result != nil && current.Code == "rin" && result.Rings != nil {
						*result.Rings++
					} else if result != nil && current.Code == "amu" && result.Amulets != nil {
						*result.Amulets++
					}
				} else if result := harvestResult(ctx); result != nil {
					result.Runes = append(result.Runes, current.Name)
				}
				log.Info(message, "code", runeItem.Code, "unit_id", runeItem.UnitID, "position", current.Position)
				markKlaraProgress(parent)
				return nil
			}
			continue
		}
		if current.Location != world.ItemLocationGround || current.Position != position {
			return fmt.Errorf("rune pickup lost the verified ground target before clicking")
		}
		if keyPickup {
			count, known := klaraKeyCount(state)
			if !klaraKeyPickupFits(count, known, current) {
				return nil
			}
			keysBefore = count
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !showItemsTapped {
			if world.Distance(state.Player.Position, position) > klaraLootReach {
				return fmt.Errorf("rune pickup target is outside interaction range")
			}
			// Timed Show Items needs one tap. Start probing on a fresh tick
			// after the key is released and still require the live hover ID.
			if err := ctrl.PressKey("alt"); err != nil {
				return fmt.Errorf("show ground items for rune pickup: %w", err)
			}
			showItemsTapped = true
			continue
		}
		if world.Distance(state.Player.Position, position) > klaraLootReach {
			return fmt.Errorf("rune pickup target moved outside interaction range")
		}
		if aimed && state.Hover.Matches(world.HoverUnitTypeItem, runeItem.UnitID) {
			if allowed, ok := ctx.Value(klaraLootCellsKey{}).(klaraLootCells); ok {
				if reason, blocked := klaraPickupBlock(state, allowed, keyPickup); reason != "" {
					log.Info("pickup skipped to protect inventory cells", "code", current.Code,
						"reason", reason, "blocking_cells", blocked.coordinates(),
						"reserved_key_cells", (blocked & allowed.keys).coordinates())
					return nil
				}
				if current.Code == "cm3" && !klaraLootFits(state, allowed.loot, current) {
					log.Info("grand charm pickup skipped because three consecutive inventory cells are unavailable")
					return nil
				}
			}
			if err := ctrl.Click(input.MouseLeft); err != nil {
				return fmt.Errorf("click verified rune label: %w", err)
			}
			clicked = true
			continue
		}
		if candidates == nil {
			win, ok := ctrl.Window()
			if !ok {
				return fmt.Errorf("rune pickup window unavailable")
			}
			x, y, ok := cfg.Projector().Project(state.Player.Position, position, win)
			if !ok {
				return fmt.Errorf("rune pickup ground position could not be projected")
			}
			frame, err := ctrl.CaptureClient()
			if err != nil {
				return fmt.Errorf("capture loot labels: %w", err)
			}
			candidates = lootLabelPoints(frame, image.Pt(x, y), runeItem.Code)
			log.Info("loot labels detected", "candidates", len(candidates), "unit_id", runeItem.UnitID, "code", runeItem.Code)
		}
		if next == len(candidates) {
			return fmt.Errorf("no loot label matched %s unit %d", runeItem.Code, runeItem.UnitID)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		point := candidates[next]
		if err := ctrl.MoveTo(point.X, point.Y); err != nil {
			return fmt.Errorf("aim at orange loot label: %w", err)
		}
		next++
		aimed = true
	}
}

// lootLabelPoints groups glyph fragments by the expected ground label color.
// Color only proposes cursor positions. The live hover check identifies items.
func lootLabelPoints(frame *image.RGBA, origin image.Point, code string) []image.Point {
	bounds := frame.Bounds()
	// Stacked labels can be displaced well away from the projected drop.
	// Exclude the outer frame and HUD, then rank by the projected position.
	region := image.Rect(bounds.Min.X+64, bounds.Min.Y+64, bounds.Max.X-64, bounds.Max.Y-140).Intersect(bounds)
	var labels []image.Rectangle
	for y := region.Min.Y; y < region.Max.Y; y++ {
		first, last := -1, -1
		merge := func() {
			if first < 0 || last-first < 5 {
				return
			}
			line := image.Rect(first, y, last+1, y+1)
			for i := len(labels) - 1; i >= 0; i-- {
				if labels[i].Inset(-3).Overlaps(line) {
					labels[i] = labels[i].Union(line)
					return
				}
			}
			labels = append(labels, line)
		}
		for x := region.Min.X; x < region.Max.X; x++ {
			color := frame.RGBAAt(x, y)
			r, g, b := int(color.R), int(color.G), int(color.B)
			orange := r >= 160 && g >= 75 && r-g >= 30 && g-b >= 50
			neutral := min(r, g, b) >= 165 && max(r, g, b)-min(r, g, b) <= 28
			yellow := min(r, g) >= 180 && max(r, g)-min(r, g) <= 35 && g-b >= 65
			matches := orange
			switch code {
			case "key":
				matches = neutral
			case "rin", "amu":
				matches = yellow
			case "cm1", "cm3":
				// Magic charms have blue labels, while unique charms have muted gold labels.
				matches = (b >= 150 && b-r >= 45 && b-g >= 30) || (r >= 135 && r >= g && g-b >= 25 && r-g <= 65)
			}
			if !matches {
				continue
			}
			if first < 0 || x-last > 10 {
				merge()
				first = x
			}
			last = x
		}
		merge()
	}
	points := make([]image.Point, 0, len(labels))
	for _, label := range labels {
		if label.Dx() >= 22 && label.Dx() <= 300 && label.Dy() >= 8 && label.Dy() <= 24 {
			points = append(points, label.Min.Add(label.Size().Div(2)))
		}
	}
	distanceSquared := func(point image.Point) int {
		d := point.Sub(origin)
		return d.X*d.X + d.Y*d.Y
	}
	sort.SliceStable(points, func(i, j int) bool { return distanceSquared(points[i]) < distanceSquared(points[j]) })
	return points
}
