package app

import (
	"testing"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func TestKlaraGrandCharmNeedsThreeConsecutiveCells(t *testing.T) {
	charm := world.Item{Code: "cm3", Quality: world.ItemQualityMagic, Width: 1, Height: 3}
	cells := klaraInventoryCells(1<<2 | 1<<12 | 1<<22)
	if !klaraPersonalLoot(charm) || !klaraLootFits(world.State{}, cells, charm) {
		t.Fatal("a magic grand charm should fit in three consecutive loot cells")
	}
	if klaraLootFits(world.State{}, cells&^(1<<12)|(1<<13), charm) {
		t.Fatal("three free cells with a gap cannot hold a grand charm")
	}
}

func TestKlaraPickupProtectsInventoryCells(t *testing.T) {
	protected := world.Item{
		Code: "key", GridX: 3, GridY: 3, Width: 1, Height: 1,
		PlayerOwned: true, Location: world.ItemLocationInventory,
	}
	allowed := klaraLootCells{loot: klaraAllInventoryCells &^ klaraItemCells(protected)}
	state := world.State{Items: []world.Item{protected}}
	klaraPickupHasAllowedSpace := func(state world.State, cells klaraLootCells, key bool) bool {
		reason, _ := klaraPickupBlock(state, cells, key)
		return reason == ""
	}
	if !klaraPickupHasAllowedSpace(state, allowed, false) {
		t.Fatal("ordinary pickup should be allowed when the protected cell is occupied")
	}
	if klaraPickupHasAllowedSpace(state, allowed, true) {
		t.Fatal("key pickup could merge into the protected stack")
	}
	if klaraPickupHasAllowedSpace(world.State{}, allowed, false) {
		t.Fatal("pickup could land in the empty protected cell")
	}
	allowed.keys = klaraItemCells(protected)
	if !klaraPickupHasAllowedSpace(state, allowed, true) || !klaraPickupHasAllowedSpace(world.State{}, allowed, true) {
		t.Fatal("keys should be allowed to merge or land in a reserved key cell")
	}
	reason, blocked := klaraPickupBlock(world.State{}, allowed, false)
	if reason != "protected cells are empty" || blocked != allowed.keys {
		t.Fatalf("empty key cell should block ordinary loot, got %q at %v", reason, blocked.coordinates())
	}
	if positions := blocked.coordinates(); len(positions) != 1 || positions[0] != "row 4, column 4" {
		t.Fatalf("unexpected diagnostic coordinates: %v", positions)
	}
}
