package app

import (
	"testing"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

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
