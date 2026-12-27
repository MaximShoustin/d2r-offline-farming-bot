package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/pathing"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func loadKlaraHarvestCapture(file string, route pathing.Route) ([len(klaraChestPositions)]world.Position, [len(klaraChestPositions)]int, error) {
	var positions [len(klaraChestPositions)]world.Position
	var ends [len(klaraChestPositions)]int
	var draft struct {
		Character   string
		Difficulty  string
		GameVersion string       `json:"game_version"`
		MapSeed     uint32       `json:"map_seed"`
		Area        world.AreaID `json:"area_id"`
		Waypoint    world.Position
		Points      []world.Position
		Chests      []struct {
			world.Position
			ObjectID   uint32 `json:"objectId"`
			PointIndex int    `json:"pointIndex"`
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return positions, ends, fmt.Errorf("read harvest capture: %w", err)
	}
	if err := json.Unmarshal(data, &draft); err != nil {
		return positions, ends, fmt.Errorf("decode harvest capture: %w", err)
	}
	points := route.Segments[0].Points
	if !strings.EqualFold(draft.Character, route.Binding.CharacterName) || draft.Difficulty != "hell" ||
		draft.GameVersion != route.Binding.GameVersion || draft.MapSeed != *route.Binding.MapSeed ||
		draft.Area != world.LowerKurast || len(draft.Points) != len(points) || len(draft.Chests) != len(positions) {
		return positions, ends, fmt.Errorf("harvest capture does not match the route binding or point count")
	}
	for i, point := range points {
		if draft.Points[i] != (world.Position{X: point.X, Y: point.Y}) {
			return positions, ends, fmt.Errorf("harvest capture differs from route at point %d", i)
		}
	}
	// This recorder is bound to the single, live-verified Act III waypoint anchor.
	anchor := fmt.Sprintf("v=1|area=79|o:237:%d,%d;", draft.Waypoint.X, draft.Waypoint.Y)
	if route.Binding.LayoutFingerprint.Hash != fmt.Sprintf("%x", sha256.Sum256([]byte(anchor))) ||
		world.Distance(draft.Points[0], draft.Waypoint) > 7 {
		return positions, ends, fmt.Errorf("harvest capture waypoint does not match the route layout")
	}
	seen := make(map[world.Position]bool)
	previous := 0
	for i, chest := range draft.Chests {
		if !world.IsSuperChestID(chest.ObjectID) || seen[chest.Position] ||
			chest.PointIndex <= previous || chest.PointIndex >= len(points) ||
			world.Distance(draft.Points[chest.PointIndex], chest.Position) > 7 {
			return positions, ends, fmt.Errorf("harvest capture chest %d has no distinct in-range approach", i+1)
		}
		seen[chest.Position] = true
		positions[i], ends[i] = chest.Position, chest.PointIndex
		previous = chest.PointIndex
	}
	if previous != len(points)-1 {
		return positions, ends, fmt.Errorf("harvest capture must end at the final chest")
	}
	return positions, ends, nil
}
