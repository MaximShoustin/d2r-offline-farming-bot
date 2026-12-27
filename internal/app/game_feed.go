package app

import (
	"sync"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

const gameFeedCapacity = 256

// GameFeedEvent is a diagnostic observation from a poll or an OS input attempt.
type GameFeedEvent struct {
	Sequence uint64    `json:"sequence"`
	At       time.Time `json:"at"`
	Source   string    `json:"source"`
	Action   string    `json:"action"`
	Data     any       `json:"data"`
	Error    string    `json:"error,omitempty"`
}

// GameFeedView holds the latest read and the bounded history of observed changes and inputs.
type GameFeedView struct {
	Snapshot  *memory.Snapshot `json:"snapshot"`
	Events    []GameFeedEvent  `json:"events"`
	RuneStash *RuneStashView   `json:"rune_stash,omitempty"`
}

// RuneStashView contains the last verified read of the Runes tab.
type RuneStashView struct {
	ReadAt time.Time        `json:"read_at"`
	Runes  []RuneStashCount `json:"runes"`
}

// RuneStashCount reports the stored quantity for a catalog rune.
type RuneStashCount struct {
	Name  string `json:"name"`
	Count uint32 `json:"count"`
}

// GameFeed collects local diagnostics across the desktop monitor and worker runtimes.
// It retains observations in memory and does not participate in gameplay decisions.
type GameFeed struct {
	mu                   sync.Mutex
	latest               *memory.Snapshot
	events               [gameFeedCapacity]GameFeedEvent
	next                 int
	count                int
	sequence             uint64
	runeStash            *RuneStashView
	lastRuneStashAttempt time.Time
	// cursorPickup holds the unit ID last seen moving from ground to cursor.
	cursorPickup uint32
}

func (f *GameFeed) observeRuneStash(probe *memory.ProbeReader, snapshot memory.Snapshot) {
	if !snapshot.Valid || !snapshot.UI.StashOpen {
		return
	}
	now := time.Now()
	f.mu.Lock()
	if (f.runeStash != nil && now.Sub(f.runeStash.ReadAt) < time.Minute) ||
		now.Sub(f.lastRuneStashAttempt) < 2*time.Second {
		f.mu.Unlock()
		return
	}
	f.lastRuneStashAttempt = now
	f.mu.Unlock()
	tab, err := probe.InspectCollectionTab(snapshot)
	if err != nil || tab != string(world.StorageTabRunes) {
		return
	}
	counts, err := probe.InspectCollectionCounts(snapshot)
	if err != nil {
		return
	}
	tab, err = probe.InspectCollectionTab(snapshot)
	if err != nil || tab != string(world.StorageTabRunes) {
		return
	}
	byID := make(map[uint32]uint32, len(counts))
	for _, count := range counts {
		byID[count.TxtFileNo] = count.Count
	}
	view := RuneStashView{ReadAt: time.Now()}
	for _, item := range world.ItemCatalogEntries() {
		if item.Type == "rune" {
			view.Runes = append(view.Runes, RuneStashCount{Name: item.Name, Count: byID[item.TxtFileNo]})
		}
	}
	f.mu.Lock()
	f.runeStash = &view
	f.mu.Unlock()
}

func (f *GameFeed) observeSnapshot(snapshot memory.Snapshot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Probe results own their data. Earlier samples can be released as soon as the
	// latest sample advances, even while the API serializes an earlier view.
	f.latest = &snapshot
}

func (f *GameFeed) observeInput(action string, data map[string]any, err error) {
	event := GameFeedEvent{At: time.Now(), Source: "input", Action: action, Data: data}
	if err != nil {
		event.Error = err.Error()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.append(event)
}

func (f *GameFeed) observeWorld(previous, current world.State) {
	f.mu.Lock()
	defer f.mu.Unlock()

	cursorPickup := f.cursorPickup
	f.cursorPickup = 0
	// A loading screen, area transition or invalid read breaks continuity.
	// Ground items leaving the unit table alone never establish pickup.
	if !previous.Valid || !current.Valid || previous.Area.ID != current.Area.ID {
		return
	}
	if previous.Player.Position != current.Player.Position {
		f.append(GameFeedEvent{At: current.At, Source: "read", Action: "player_moved", Data: map[string]any{
			"from": previous.Player.Position, "to": current.Player.Position,
		}})
	}
	f.observeWindows(current.At, previous.UI, current.UI)
	if previous.Hover != current.Hover {
		action := "hover_cleared"
		target := previous.Hover
		if current.Hover.IsHovered {
			action = "hover_target_changed"
			target = current.Hover
		}
		f.append(GameFeedEvent{At: current.At, Source: "read", Action: action, Data: map[string]any{
			"unit_type": target.UnitType.String(), "unit_id": target.UnitID,
		}})
	}
	before := make(map[uint32]world.Item, len(previous.Items))
	for _, item := range previous.Items {
		before[item.UnitID] = item
	}
	for _, item := range current.Items {
		prior, known := before[item.UnitID]
		delete(before, item.UnitID)
		action := "item_seen"
		if known {
			fromGround := prior.Location == world.ItemLocationGround ||
				(prior.Location == world.ItemLocationCursor && item.UnitID != 0 && cursorPickup == item.UnitID)
			if fromGround && item.Location == world.ItemLocationCursor {
				f.cursorPickup = item.UnitID
			}
			if prior.Location == item.Location && prior.Page == item.Page && prior.GridX == item.GridX &&
				prior.GridY == item.GridY && prior.Quantity == item.Quantity && prior.QuantityKnown == item.QuantityKnown {
				continue
			}
			action = "item_changed"
			if fromGround && item.Location == world.ItemLocationInventory && item.PlayerOwned {
				action = "item_picked_up"
			}
		}
		data := map[string]any{"item": item}
		if known {
			data["previous"] = prior
		}
		f.append(GameFeedEvent{At: current.At, Source: "read", Action: action, Data: data})
	}
	for _, item := range previous.Items {
		if _, missing := before[item.UnitID]; missing {
			f.append(GameFeedEvent{At: current.At, Source: "read", Action: "item_no_longer_seen", Data: item})
		}
	}
}

func (f *GameFeed) observeWindows(at time.Time, previous, current world.UIState) {
	type trackedWindow struct {
		name          string
		before, after bool
	}
	windows := []trackedWindow{
		{"inventory", previous.InventoryOpen, current.InventoryOpen},
		{"npc interaction", previous.NPCInteractOpen, current.NPCInteractOpen},
		{"vendor", previous.NPCShopOpen, current.NPCShopOpen},
		{"stash", previous.StashOpen, current.StashOpen},
		{"quit menu", previous.QuitMenuOpen, current.QuitMenuOpen},
	}
	if previous.WaypointOpenKnown && current.WaypointOpenKnown {
		windows = append(windows, trackedWindow{"waypoint", previous.WaypointOpen, current.WaypointOpen})
	}
	if previous.CubeOpenKnown && current.CubeOpenKnown {
		windows = append(windows, trackedWindow{"cube", previous.CubeOpen, current.CubeOpen})
	}
	if previous.CharacterOpenKnown && current.CharacterOpenKnown {
		windows = append(windows, trackedWindow{"character", previous.CharacterOpen, current.CharacterOpen})
	}
	for _, window := range windows {
		if window.before == window.after {
			continue
		}
		action := "window_closed"
		if window.after {
			action = "window_opened"
		}
		f.append(GameFeedEvent{At: at, Source: "read", Action: action, Data: map[string]any{"window": window.name}})
	}
}

func (f *GameFeed) append(event GameFeedEvent) {
	f.sequence++
	event.Sequence = f.sequence
	f.events[f.next] = event
	f.next = (f.next + 1) % gameFeedCapacity
	f.count = min(f.count+1, gameFeedCapacity)
}

// View returns events newest first and the latest probe result.
func (f *GameFeed) View() GameFeedView {
	if f == nil {
		return GameFeedView{Events: []GameFeedEvent{}}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	view := GameFeedView{Snapshot: f.latest, Events: make([]GameFeedEvent, f.count), RuneStash: f.runeStash}
	for i := range view.Events {
		view.Events[i] = f.events[(f.next+gameFeedCapacity-1-i)%gameFeedCapacity]
	}
	return view
}
