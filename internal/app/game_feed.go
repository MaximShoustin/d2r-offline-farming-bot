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
	At     time.Time `json:"at"`
	Source string    `json:"source"`
	Action string    `json:"action"`
	Data   any       `json:"data"`
	Error  string    `json:"error,omitempty"`
}

// GameFeedView holds the latest read and the bounded history of observed changes and inputs.
type GameFeedView struct {
	Snapshot *memory.Snapshot `json:"snapshot"`
	Events   []GameFeedEvent  `json:"events"`
}

// GameFeed collects local diagnostics across the desktop monitor and worker runtimes.
// It retains observations in memory and does not participate in gameplay decisions.
type GameFeed struct {
	mu     sync.Mutex
	latest *memory.Snapshot
	events [gameFeedCapacity]GameFeedEvent
	next   int
	count  int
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
	// A loading screen, area transition or invalid read breaks continuity.
	// Ground items leaving the unit table alone never establish pickup.
	if !previous.Valid || !current.Valid || previous.Area.ID != current.Area.ID {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if previous.Player.Position != current.Player.Position {
		f.append(GameFeedEvent{At: current.At, Source: "read", Action: "player_moved", Data: map[string]any{
			"from": previous.Player.Position, "to": current.Player.Position,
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
			if prior.Location == item.Location && prior.Page == item.Page && prior.GridX == item.GridX &&
				prior.GridY == item.GridY && prior.Quantity == item.Quantity && prior.QuantityKnown == item.QuantityKnown {
				continue
			}
			action = "item_changed"
			if prior.Location == world.ItemLocationGround && item.Location == world.ItemLocationInventory && item.PlayerOwned {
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

func (f *GameFeed) append(event GameFeedEvent) {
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
	view := GameFeedView{Snapshot: f.latest, Events: make([]GameFeedEvent, f.count)}
	for i := range view.Events {
		view.Events[i] = f.events[(f.next+gameFeedCapacity-1-i)%gameFeedCapacity]
	}
	return view
}
