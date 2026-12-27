package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

type harvestExcludedRunesKey struct{}

// HarvestRunePreference describes the pickup choice for a catalog rune.
type HarvestRunePreference struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Collect bool   `json:"collect"`
}

func (s *HarvestJobs) runePreferencesPath() string {
	return filepath.Join(filepath.Dir(s.path), "harvest-runes.json")
}

func (s *HarvestJobs) excludedRunes() (map[string]bool, error) {
	excluded := make(map[string]bool)
	data, err := os.ReadFile(s.runePreferencesPath())
	if errors.Is(err, os.ErrNotExist) {
		return excluded, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read rune choices: %w", err)
	}
	if err := json.Unmarshal(data, &excluded); err != nil {
		return nil, fmt.Errorf("decode rune choices: %w", err)
	}
	if excluded == nil {
		excluded = make(map[string]bool)
	}
	return excluded, nil
}

// RunePreferences returns the current choices for the Lower Kurast catalog.
func (s *HarvestJobs) RunePreferences() ([]HarvestRunePreference, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	excluded, err := s.excludedRunes()
	if err != nil {
		return nil, err
	}
	var preferences []HarvestRunePreference
	for _, item := range world.ItemCatalogEntries() {
		if item.Type == "rune" {
			preferences = append(preferences, HarvestRunePreference{Code: item.Code, Name: item.Name, Collect: !excluded[item.Code]})
		}
	}
	return preferences, nil
}

// SetRunePreference saves a pickup choice for future Lower Kurast jobs.
func (s *HarvestJobs) SetRunePreference(code string, collect bool) error {
	found := false
	for _, item := range world.ItemCatalogEntries() {
		if item.Type == "rune" && item.Code == code {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("unknown rune code %q", code)
	}
	return s.setPickupPreference(code, collect)
}

var harvestLootOptions = []HarvestRunePreference{
	{Code: "rin", Name: "Rare rings"},
	{Code: "amu", Name: "Rare amulets"},
	{Code: "cm1", Name: "Small charms"},
	{Code: "cm3", Name: "Grand charms"},
}

// LootPreferences returns the current non-rune pickup choices.
func (s *HarvestJobs) LootPreferences() ([]HarvestRunePreference, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	excluded, err := s.excludedRunes()
	if err != nil {
		return nil, err
	}
	options := append([]HarvestRunePreference(nil), harvestLootOptions...)
	for i := range options {
		options[i].Collect = !excluded[options[i].Code]
	}
	return options, nil
}

// SetLootPreference saves one non-rune pickup choice for future jobs.
func (s *HarvestJobs) SetLootPreference(code string, collect bool) error {
	for _, option := range harvestLootOptions {
		if option.Code == code {
			return s.setPickupPreference(code, collect)
		}
	}
	return fmt.Errorf("unknown loot code %q", code)
}

func (s *HarvestJobs) setPickupPreference(code string, collect bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	excluded, err := s.excludedRunes()
	if err != nil {
		return err
	}
	if collect {
		delete(excluded, code)
	} else {
		excluded[code] = true
	}
	data, err := json.MarshalIndent(excluded, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomicYAML(s.runePreferencesPath(), data, "harvest-runes"); err != nil {
		return fmt.Errorf("save rune choices: %w", err)
	}
	return nil
}

func collectHarvestItem(ctx context.Context, code string) bool {
	excluded, _ := ctx.Value(harvestExcludedRunesKey{}).(map[string]bool)
	return !excluded[code]
}
