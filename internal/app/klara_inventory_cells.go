package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

type klaraInventoryCells uint64
type klaraLootCellsKey struct{}

type klaraLootCells struct {
	loot klaraInventoryCells
	keys klaraInventoryCells
}

const klaraAllInventoryCells klaraInventoryCells = 1<<40 - 1

func loadKlaraLootCells(dir string) (klaraLootCells, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, "loot-cells.json"))
	if errors.Is(err, os.ErrNotExist) {
		return klaraLootCells{}, false, nil
	}
	if err != nil {
		return klaraLootCells{}, false, fmt.Errorf("read Klara loot cells: %w", err)
	}
	var config struct {
		Mask *klaraInventoryCells `json:"mask"`
		Keys klaraInventoryCells  `json:"key_mask"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return klaraLootCells{}, false, fmt.Errorf("parse Klara loot cells: %w", err)
	}
	if config.Mask == nil || (*config.Mask|config.Keys)&^klaraAllInventoryCells != 0 || *config.Mask&config.Keys != 0 {
		return klaraLootCells{}, false, fmt.Errorf("Klara loot and key cells require valid, non-overlapping masks")
	}
	return klaraLootCells{loot: *config.Mask, keys: config.Keys}, true, nil
}

func klaraItemCells(item world.Item) klaraInventoryCells {
	if item.GridX < 0 || item.GridY < 0 || item.Width < 1 || item.Height < 1 ||
		item.GridX+item.Width > 10 || item.GridY+item.Height > 4 {
		return 0
	}
	var cells klaraInventoryCells
	for y := item.GridY; y < item.GridY+item.Height; y++ {
		for x := item.GridX; x < item.GridX+item.Width; x++ {
			cells |= 1 << (y*10 + x)
		}
	}
	return cells
}

func klaraOccupiedCells(state world.State) (klaraInventoryCells, error) {
	var occupied klaraInventoryCells
	for _, item := range state.InventoryItems() {
		cells := klaraItemCells(item)
		if cells == 0 || cells&occupied != 0 {
			return 0, fmt.Errorf("cannot verify inventory cells for %s at (%d, %d)", item.Name, item.GridX, item.GridY)
		}
		occupied |= cells
	}
	return occupied, nil
}

func (cells klaraInventoryCells) coordinates() []string {
	var positions []string
	for index := range 40 {
		if cells&(1<<index) != 0 {
			positions = append(positions, fmt.Sprintf("row %d, column %d", index/10+1, index%10+1))
		}
	}
	return positions
}

func klaraLootFits(state world.State, allowed klaraInventoryCells, item world.Item) bool {
	occupied, err := klaraOccupiedCells(state)
	if err != nil {
		return false
	}
	free := allowed &^ occupied
	for y := range 4 {
		for x := range 10 {
			placement := klaraItemCells(world.Item{GridX: x, GridY: y, Width: item.Width, Height: item.Height})
			if placement != 0 && placement&^free == 0 {
				return true
			}
		}
	}
	return false
}

func klaraPickupBlock(state world.State, cells klaraLootCells, key bool) (string, klaraInventoryCells) {
	occupied, err := klaraOccupiedCells(state)
	if err != nil {
		return err.Error(), 0
	}
	allowed := cells.loot
	if key {
		allowed |= cells.keys
	}
	// D2R chooses the destination for a ground click. Every empty cell must
	// be allowed, and a key must not merge into a protected stack.
	if blocked := klaraAllInventoryCells &^ (occupied | allowed); blocked != 0 {
		return "protected cells are empty", blocked
	}
	if allowed&^occupied == 0 {
		return "allowed cells are full", allowed
	}
	if key {
		for _, item := range state.InventoryItems() {
			if blocked := klaraItemCells(item) &^ allowed; item.Code == "key" && blocked != 0 {
				return "key could merge into a protected stack", blocked
			}
		}
	}
	return "", 0
}
