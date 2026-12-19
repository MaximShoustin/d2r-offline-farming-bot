package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/pathing"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

func TestKlaraKeyRefillLimits(t *testing.T) {
	active := false
	for _, step := range []struct {
		keys int
		want bool
	}{
		{12, false}, {11, true}, {12, true}, {35, true}, {36, false}, {35, false},
	} {
		active = klaraKeyRefillActive(active, step.keys, true)
		if active != step.want {
			t.Fatalf("at %d keys, refill active = %t, want %t", step.keys, active, step.want)
		}
	}
	single := world.Item{Quantity: 1, QuantityKnown: true}
	pair := world.Item{Quantity: 2, QuantityKnown: true}
	if !klaraKeyPickupFits(35, true, single) || klaraKeyPickupFits(35, true, pair) ||
		klaraKeyPickupFits(36, true, single) || klaraKeyPickupFits(11, false, single) ||
		klaraKeyPickupFits(11, true, world.Item{}) {
		t.Fatal("pickup must fit under the cap and have verified inventory and drop quantities")
	}
}

func TestKlaraTeleportTrialRejectsUnverifiedState(t *testing.T) {
	valid := world.State{
		Valid: true, Phase: world.GamePhaseInGame, Area: world.LookupArea(world.LowerKurast),
		Identity: world.GameIdentity{
			Valid: true, CharacterName: "klara", Class: world.CharacterClassSorceress,
			DifficultyKnown: true, Difficulty: 2, MapSeedKnown: true, MapSeed: klaraLowerKurastMapSeed,
		},
		Player: world.Player{RightSkillID: memory.SkillTeleport, HP: 820, MaxHP: 820},
		UI:     world.UIState{WaypointOpenKnown: true, CharacterOpenKnown: true},
	}
	if err := verifyKlaraTeleportTrialState(valid); err != nil {
		t.Fatal(err)
	}
	atThreshold := valid
	atThreshold.Player.HP = 574
	if err := verifyKlaraTeleportTrialState(atThreshold); err != nil {
		t.Fatalf("70%% life should pass: %v", err)
	}
	for name, edit := range map[string]func(*world.State){
		"unknown difficulty": func(s *world.State) { s.Identity.DifficultyKnown = false },
		"wrong character":    func(s *world.State) { s.Identity.CharacterName = "KlaraTwo" },
		"wrong seed":         func(s *world.State) { s.Identity.MapSeed++ },
		"wrong skill":        func(s *world.State) { s.Player.RightSkillID = 0 },
		"low life":           func(s *world.State) { s.Player.HP = 573 },
		"unknown life":       func(s *world.State) { s.Player.MaxHP = 0 },
		"waypoint open":      func(s *world.State) { s.UI.WaypointOpen = true },
		"waypoint unknown":   func(s *world.State) { s.UI.WaypointOpenKnown = false },
		"loading":            func(s *world.State) { s.Phase = world.GamePhaseLoading },
	} {
		t.Run(name, func(t *testing.T) {
			state := valid
			edit(&state)
			if err := verifyKlaraTeleportTrialState(state); err == nil {
				t.Fatal("unverified state passed trial admission")
			}
		})
	}
}

func TestKlaraMovementTrialSplitsEdgeHop(t *testing.T) {
	win := input.WindowInfo{ClientWidth: 1920, ClientHeight: 1080}
	projector := pathing.DefaultConfig().Projector()
	projector.TileWidth *= 1.5
	projector.TileHeight *= 1.5
	from, destination := world.Position{X: 5883, Y: 2993}, world.Position{X: 5862, Y: 2978}
	target, x, y, err := planKlaraTeleportHop(projector, win, from, destination, true)
	if err != nil || target == destination || x < 64 || y < 64 || world.Distance(target, destination) >= world.Distance(from, destination) {
		t.Fatalf("planned target=%v client=(%d,%d) error=%v", target, x, y, err)
	}
}

func TestKlaraHarvestFailureRecovery(t *testing.T) {
	for _, tc := range []struct {
		name        string
		life        uint32
		failure     error
		wantCalls   int
		wantReentry bool
	}{
		{"failed Teleport", 820, errors.Join(errKlaraHarvestTeleport, context.DeadlineExceeded), 1, true},
		{"life guard during Teleport", 573, errors.Join(errKlaraHarvestTeleport, errKlaraLifeGuard), 1, false},
		{"death", 0, errKlaraHarvestTeleport, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := world.State{
				Valid: true, Phase: world.GamePhaseInGame, Area: world.LookupArea(world.LowerKurast),
				Identity: world.GameIdentity{Valid: true, CharacterName: "Klara", Class: world.CharacterClassSorceress,
					DifficultyKnown: true, Difficulty: 2, MapSeedKnown: true, MapSeed: klaraLowerKurastMapSeed},
				Player: world.Player{HP: tc.life, MaxHP: 820},
				UI:     world.UIState{WaypointOpenKnown: true, CharacterOpenKnown: true},
			}
			calls := 0
			err := finishKlaraHarvestFailure(state, tc.failure, func(reenter bool) error {
				calls++
				if reenter != tc.wantReentry {
					t.Errorf("reentry = %t, want %t", reenter, tc.wantReentry)
				}
				return nil
			})
			if calls != tc.wantCalls || !errors.Is(err, tc.failure) {
				t.Fatalf("recovery calls = %d, want %d, error = %v", calls, tc.wantCalls, err)
			}
		})
	}
}

func TestObserveKlaraTeleportStopsOnLostInput(t *testing.T) {
	ticks := make(chan time.Time, 1)
	ticks <- time.Now()
	stopped := errors.New("focus lost")
	_, err := observeKlaraTeleport(context.Background(), ticks, world.Position{}, world.Position{X: 10}, world.Position{X: 10}, time.Second, func() (world.State, error) {
		return world.State{}, stopped
	})
	if !errors.Is(err, stopped) {
		t.Fatalf("result = %v, want focus loss", err)
	}
}

func TestObserveKlaraTeleportAcceptsRecordedApproachAfterOvershoot(t *testing.T) {
	from := world.Position{X: 5208, Y: 2921}
	target := world.Position{X: 5210, Y: 2928}
	destination := world.Position{X: 5212, Y: 2934}
	for _, tc := range []struct {
		name     string
		pos      world.Position
		accepted bool
	}{
		{"recorded approach", world.Position{X: 5215, Y: 2932}, true},
		{"outside both tolerances", world.Position{X: 5225, Y: 2932}, false},
		{"no movement", from, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ticks := make(chan time.Time, 1)
			ticks <- time.Now()
			pos, err := observeKlaraTeleport(context.Background(), ticks, from, target, destination, 20*time.Millisecond, func() (world.State, error) {
				return world.State{Player: world.Player{Position: tc.pos}}, nil
			})
			if tc.accepted {
				if err != nil || pos != tc.pos {
					t.Fatalf("recorded landing = %v, %v", pos, err)
				}
			} else if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("expected unconfirmed landing, got %v, %v", pos, err)
			}
		})
	}
}
