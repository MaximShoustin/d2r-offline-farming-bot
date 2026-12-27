package app

import (
	"testing"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func TestGameFeedObservesWindowTransitions(t *testing.T) {
	var feed GameFeed
	closed := world.State{Valid: true}
	open := closed
	open.UI = world.UIState{InventoryOpen: true, CubeOpen: true, CubeOpenKnown: true}
	feed.observeWorld(closed, open)
	feed.observeWorld(open, open)
	feed.observeWorld(open, closed)
	events := feed.View().Events
	if len(events) != 2 || events[0].Action != "window_closed" || events[1].Action != "window_opened" {
		t.Fatalf("unexpected window events: %+v", events)
	}
	for _, event := range events {
		if got := event.Data.(map[string]any)["window"]; got != "inventory" {
			t.Fatalf("window = %v, want inventory", got)
		}
	}
}

func TestGameFeedDistinguishesPickupFromDisappearance(t *testing.T) {
	var feed GameFeed
	previous := world.State{Valid: true, Items: []world.Item{
		{UnitID: 1, Location: world.ItemLocationGround},
		{UnitID: 2, Location: world.ItemLocationGround},
	}}
	current := world.State{Valid: true, Items: []world.Item{
		{UnitID: 1, Location: world.ItemLocationInventory, PlayerOwned: true},
	}}
	feed.observeWorld(previous, current)
	events := feed.View().Events
	if len(events) != 2 || events[0].Action != "item_no_longer_seen" || events[1].Action != "item_picked_up" {
		t.Fatalf("unexpected feed events: %+v", events)
	}

	current.Valid = false
	feed.observeWorld(previous, current)
	if got := len(feed.View().Events); got != 2 {
		t.Fatalf("invalid snapshot produced item changes: %d events", got)
	}
}

func TestGameFeedRecognizesPickupViaCursor(t *testing.T) {
	state := func(location world.ItemLocation) world.State {
		return world.State{Valid: true, Items: []world.Item{
			{UnitID: 267, Location: location, PlayerOwned: location == world.ItemLocationInventory},
		}}
	}
	cursor := state(world.ItemLocationCursor)
	inventory := state(world.ItemLocationInventory)
	var feed GameFeed
	feed.observeWorld(inventory, cursor)
	feed.observeWorld(cursor, inventory)
	if action := feed.View().Events[0].Action; action != "item_changed" {
		t.Fatalf("returning an inventory item from the cursor = %q", action)
	}
	feed.observeWorld(state(world.ItemLocationGround), cursor)
	feed.observeWorld(cursor, cursor)
	feed.observeWorld(cursor, inventory)
	if action := feed.View().Events[0].Action; action != "item_picked_up" {
		t.Fatalf("ground item placed in inventory via cursor = %q", action)
	}
}
