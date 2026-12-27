package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/input"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/pathing"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/process"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/town"
	"github.com/Tyniann/d2r-offline-farming-bot/internal/world"
)

// RunKlaraTeleportTrial checks the isolated 3.4.95032 teleport scenario.
// With cast enabled it confirms every landing and stops on the first failure.
// Town-based trials stop after either one verified restart or one chest interaction.
func RunKlaraTeleportTrial(ctx context.Context, log *slog.Logger, routePath, townPath, stashRune, docksRune, harvestCapture string, players int, cast, movementOnly, restart, cycle, chest, remaining, pickup, stash, deposit, harvest, stashWalk, selectRunes, healOnly, simulateMiss, nextSpawn bool) error {
	route, err := pathing.LoadRoute(routePath)
	if err != nil {
		return fmt.Errorf("load teleport trial route: %w", err)
	}
	if !strings.EqualFold(route.Binding.CharacterName, "Klara") ||
		route.Binding.Difficulty != pathing.RouteDifficultyHell || route.Binding.GameVersion != "3.4.95032" ||
		route.Binding.MapSeed == nil || *route.Binding.MapSeed != klaraLowerKurastMapSeed ||
		route.Segments[0].FromAreaID != world.LowerKurast || route.Segments[0].Movement != pathing.RouteMovementTeleport ||
		len(route.Segments[0].Points) < 2 {
		return fmt.Errorf("teleport trial requires Klara's verified Lower Kurast Hell route")
	}
	points := route.Segments[0].Points[1:2]
	var harvestApproaches [len(klaraChestPositions)]int
	harvestChests := klaraChestPositions
	if harvest {
		points = route.Segments[0].Points[1:]
		if harvestCapture != "" {
			harvestChests, harvestApproaches, err = loadKlaraHarvestCapture(harvestCapture, route)
		} else {
			harvestApproaches, err = klaraChestApproaches(points)
		}
		if err != nil {
			return err
		}
	}
	var townRoute town.SystemEgressRoute
	if townPath != "" {
		townRoute, err = town.LoadSystemEgressRoute(townPath)
		if err != nil {
			return fmt.Errorf("load town trial route: %w", err)
		}
		if townRoute.Contract.TownArea != world.KurastDocks || townRoute.Contract.From != town.AnchorSpawn ||
			townRoute.Contract.GameVersion != route.Binding.GameVersion {
			return fmt.Errorf("town trial requires a Kurast Docks spawn route for this build")
		}
	}
	movementOnly = movementOnly || cycle || chest
	if movementOnly {
		if err := verifyKlaraChestStops(route.Segments[0].Points); err != nil {
			return err
		}
		points = route.Segments[0].Points[1:]
	}
	if chest {
		approach := world.Position{X: 5855, Y: 2976}
		end := 0
		for i, point := range points {
			if (world.Position{X: point.X, Y: point.Y}) == approach {
				end = i + 1
				break
			}
		}
		if end == 0 {
			return fmt.Errorf("first-chest trial requires the verified approach point")
		}
		points = points[:end]
	}
	attachCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	proc := process.New(log, "D2R.exe")
	if err := proc.Attach(attachCtx); err != nil {
		return fmt.Errorf("attach teleport trial: %w", err)
	}
	defer func() {
		if err := proc.Detach(); err != nil {
			log.Warn("teleport trial detach failed", "error", err)
		}
	}()
	status := proc.Status()
	if status.FileVersion != route.Binding.GameVersion || status.PrivilegeMismatch || status.VersionError != "" {
		return fmt.Errorf("teleport trial requires a readable D2R %s process", route.Binding.GameVersion)
	}
	reader := memory.NewReader(log)
	reader.Bind(proc)
	probe := memory.NewTeleportTrialProbe(reader, status.FileVersion)
	ctrl, err := input.NewController(log, input.KeyboardConfig{}, input.SafetyConfig{
		Enabled: cast, PauseHotkey: "pause", StopAfterRunHotkey: "f10", StopHotkey: "f11",
	})
	if err != nil {
		return err
	}
	if err := ctrl.Bind(status.PID); err != nil {
		return fmt.Errorf("bind teleport trial window: %w", err)
	}
	defer ctrl.Unbind()
	keyMove, _ := ctx.Value(klaraKeyMoveTrialKey{}).(klaraLootCells)
	if cast && keyMove.keys != 0 && !ctrl.Foreground() {
		if err := ctrl.Focus(); err != nil {
			return fmt.Errorf("focus Diablo for key move: %w", err)
		}
	}
	jobPreflight, _ := ctx.Value(harvestPreflightKey{}).(bool)
	if jobPreflight && !ctrl.Foreground() {
		return errors.New("Focus the D2R window before the countdown ends.")
	}
	if cast && harvestResult(ctx) != nil {
		jobCtx, cancelJob := context.WithCancel(ctx)
		events := make(chan input.HotkeyEvent, 4)
		ready := make(chan error, 1)
		ctrl.ListenHotkeys(jobCtx, events, ready)
		defer func() {
			cancelJob()
			ctrl.WaitHotkeys()
		}()
		select {
		case <-jobCtx.Done():
			return jobCtx.Err()
		case err := <-ready:
			if err != nil {
				return fmt.Errorf("register harvest safety controls: %w", err)
			}
		}
		go func() {
			for {
				select {
				case <-jobCtx.Done():
					return
				case event := <-events:
					if event.Action == input.HotkeyActionStop {
						ctrl.Stop("harvest job emergency stop")
						cancelJob()
						return
					}
				}
			}
		}()
		ctx = jobCtx
	}
	window, bound := ctrl.Window()
	if !bound || window.ClientWidth != 1920 || window.ClientHeight != 1080 {
		return fmt.Errorf("teleport trial requires a bound 1920x1080 client")
	}

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	preflightCtx, stopPreflight := context.WithTimeout(ctx, 15*time.Second)
	defer stopPreflight()
	if cast && !ctrl.Foreground() {
		log.Info("teleport trial waiting for Diablo to have focus")
	}
	var before world.State
	var initial memory.Snapshot
	for samples := 0; samples < 3; {
		select {
		case <-preflightCtx.Done():
			return fmt.Errorf("teleport trial preflight did not complete: %w", preflightCtx.Err())
		case <-ticker.C:
		}
		if cast && !ctrl.Foreground() {
			samples = 0
			continue
		}
		if jobPreflight && !ctrl.Foreground() {
			return errors.New("D2R lost focus during the readiness check.")
		}
		initial = probe.Snapshot()
		before = world.FromSnapshot(initial)
		samples++
	}
	if keyMove.keys != 0 {
		return runKlaraKeyMove(ctx, log, ctrl, func() world.State {
			return world.FromSnapshot(probe.Snapshot())
		}, before, keyMove, world.KurastDocks, cast)
	}
	resumeMenu := !before.Valid && before.Phase == world.GamePhaseMenu
	resumeTown := before.Area.ID == world.KurastDocks && world.Distance(before.Player.Position, world.Position{X: 5118, Y: 5168}) > 5
	if harvest && nextSpawn && cast && (resumeMenu || resumeTown) {
		if err := runKlaraRestartTrial(ctx, log, proc, probe, ctrl, window, ticker.C, before, true, false, false); err != nil {
			return err
		}
		initial = probe.Snapshot()
		before = world.FromSnapshot(initial)
		stopPreflight()
		preflightCtx, stopPreflight = context.WithTimeout(ctx, 15*time.Second)
		defer stopPreflight()
	}
	routeCtx := ctx
	stopProgress := func() {}
	if harvest && cast && nextSpawn {
		routeCtx, stopProgress = startKlaraProgress(ctx, klaraProgressTimeout)
	}
	defer stopProgress()
	if townPath != "" {
		if err := preflightCtx.Err(); err != nil {
			return err
		}
		if harvest || healOnly {
			log.Info("harvest town life check", "life", before.Player.HP, "max_life", before.Player.MaxHP, "stated_max_life", initial.StatedMaxHP)
			if harvest {
				keys, known := klaraKeyCount(before)
				log.Info("harvest starting key count", "keys", keys, "known", known)
			}
			if before.Player.HP == 0 || before.Player.MaxHP == 0 {
				return fmt.Errorf("harvest requires readable life before the Ormus stop, observed %d/%d", before.Player.HP, before.Player.MaxHP)
			}
		}
		if stashWalk {
			if stashRune != "" {
				var target world.Item
				for _, item := range before.InventoryItems() {
					if !cast && item.Type == "rune" {
						log.Info("inventory rune available for stash handoff", "name", item.Name, "code", item.Code, "x", item.GridX, "y", item.GridY)
					}
					if item.Type != "rune" || item.Code != stashRune {
						continue
					}
					if target.UnitID != 0 {
						return fmt.Errorf("stash handoff requires exactly one %s rune in inventory", stashRune)
					}
					target = item
				}
				if target.UnitID == 0 {
					return fmt.Errorf("stash handoff could not find rune %s in inventory", stashRune)
				}
				log.Info("stash handoff target verified", "code", target.Code, "unit_id", target.UnitID, "x", target.GridX, "y", target.GridY)
				return runKlaraStashHandoff(ctx, log, townRoute, proc, probe, ctrl, ticker.C, before, cast, []world.Item{target})
			}
			return runKlaraStashWalk(ctx, log, townRoute, proc, probe, ctrl, ticker.C, before, cast)
		}
		if harvest && cast && players != 0 {
			if err := verifyKlaraTrialIdentity(before, world.KurastDocks); err != nil {
				return err
			}
			if !ctrl.Foreground() || before.UI.WaypointOpen || before.Player.HP == 0 ||
				world.Distance(before.Player.Position, world.Position{X: 5118, Y: 5168}) > 5 {
				return fmt.Errorf("offline players command requires the verified town spawn with panels closed and Diablo focused")
			}
			if err := applyOfflinePlayersCommand(before, ctrl, players); err != nil {
				return err
			}
			log.Info("offline players command sent", "players", players)
		}
		if err := runKlaraTownTrial(routeCtx, log, townRoute, route, proc, probe, ctrl, ticker.C, initial, cast, harvest || healOnly, healOnly); err != nil {
			if harvest && nextSpawn && cast {
				stopProgress()
				return recoverKlaraHarvest(ctx, log, proc, probe, ctrl, window, ticker.C, klaraProgressFailure(routeCtx, err), true, nil)
			}
			return err
		}
		if (!cycle && !chest && !harvest) || !cast {
			return nil
		}
		// The area and coordinates can become readable while the waypoint
		// transition is still settling. Give the first cast a separate input window.
		settle := time.NewTimer(time.Second)
		defer settle.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-settle.C:
		}
		if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
			return fmt.Errorf("movement cycle lost Diablo focus or process after waypoint travel")
		}
		before = world.FromSnapshot(probe.Snapshot())
	}
	if selectRunes {
		return runKlaraSelectRunes(ctx, log, proc, probe, ctrl, ticker.C, cast, false)
	}
	if docksRune != "" {
		return runKlaraDocksPickup(ctx, log, proc, probe, ctrl, ticker.C, before, docksRune, cast)
	}
	if deposit {
		if stashRune != "" {
			return runKlaraOpenStashRuneTrial(ctx, log, proc, probe, ctrl, ticker.C, cast, stashRune)
		}
		return runKlaraAmnDepositTrial(ctx, log, proc, probe, ctrl, ticker.C, cast)
	}
	if stash {
		raw := probe.Snapshot()
		before = world.FromSnapshot(raw)
		identity := before.Identity
		if !before.Valid || before.Phase != world.GamePhaseInGame || !identity.Valid ||
			!strings.EqualFold(identity.CharacterName, "Klara") || !identity.DifficultyKnown ||
			identity.Difficulty != offlineHellDifficultyValue || !identity.MapSeedKnown || identity.MapSeed != klaraLowerKurastMapSeed {
			return fmt.Errorf("stash read requires Klara in the verified offline Hell session")
		}
		occupied, err := klaraOccupiedCells(before)
		if err != nil {
			return err
		}
		log.Info("verified empty inventory cells", "mask", uint64(klaraAllInventoryCells&^occupied))
		var keyCells klaraInventoryCells
		for _, item := range before.InventoryItems() {
			if item.Code == "key" {
				keyCells |= klaraItemCells(item)
			}
		}
		log.Info("verified inventory key cells", "mask", uint64(keyCells))
		count, known := before.CollectionCount("r11")
		log.Info("stash read", "area", before.Area.ID, "stash_open", before.UI.StashOpen, "tab_known", before.Collection.TabKnown,
			"tab", before.Collection.Tab, "amn_count_known", known, "amn_count", count)
		log.Info("stash hover", "active", before.Hover.IsHovered, "type", before.Hover.UnitType, "unit_id", before.Hover.UnitID,
			"inventory_open", before.UI.InventoryOpen)
		if before.Area.ID == world.KurastDocks {
			npc, found := before.FindNPC(memory.DiagnosticOrmusNPCID)
			log.Info("Kurast Docks heal sample", "player", before.Player.Position, "life", before.Player.HP,
				"max_life", before.Player.MaxHP, "ormus_visible", found, "ormus", npc.Position)
		}
		ui, err := probe.CaptureUIBuffer()
		if err != nil {
			return fmt.Errorf("stash UI sample: %w", err)
		}
		log.Info("stash UI sample", "anchor_index", ui.Anchor, "bytes", fmt.Sprintf("%x", ui.Bytes))
		if raw.UI.StashOpen {
			tab, tabErr := probe.InspectCollectionTab(raw)
			if tabErr != nil {
				log.Info("collection tab sample unavailable", "error", tabErr)
			} else {
				log.Info("diagnostic active collection tab", "tab", tab)
				if tab == "basic" {
					destination, err := probe.InspectStashDestination(raw)
					log.Info("diagnostic stash destination", "tab", destination, "error", err)
				}
			}
			counts, err := probe.InspectCollectionCounts(raw)
			if err != nil {
				log.Info("collection count sample unavailable", "error", err)
			}
			for _, value := range counts {
				if world.LookupItemCode(value.TxtFileNo) == "r11" {
					log.Info("diagnostic Amn collection count", "count", value.Count)
				}
			}
		}
		for _, item := range before.ItemsByLocation(world.ItemLocationInventory) {
			if item.Code == "r11" {
				log.Info("Amn in inventory", "unit_id", item.UnitID, "x", item.GridX, "y", item.GridY)
			}
		}
		for _, item := range before.Items {
			// Ring is the `rin` row in the local CASC misc.txt catalog.
			if item.Code == "rin" && item.Quality == world.ItemQualityRare &&
				(item.Location == world.ItemLocationInventory || item.Location == world.ItemLocationStash) {
				log.Info("rare ring stash sample", "unit_id", item.UnitID, "location", item.Location,
					"player_owned", item.PlayerOwned, "x", item.GridX, "y", item.GridY)
			}
		}
		return nil
	}
	if err := verifyKlaraTeleportTrialState(before); err != nil {
		return err
	}
	if remaining {
		return runKlaraRemainingChestTrial(ctx, log, proc, probe, ctrl, window, ticker.C, before, route.Segments[0].Points, cast)
	}
	if pickup {
		return runKlaraAmnPickupTrial(ctx, log, proc, probe, ctrl, ticker.C, before, cast)
	}
	layout, err := pathing.BuildLayoutFingerprint(before)
	if err != nil {
		return fmt.Errorf("teleport trial layout: %w", err)
	}
	if err := pathing.ValidateRoutePrecheck(route, pathing.RoutePrecheckInput{
		Identity: before.Identity, GameVersion: status.FileVersion, Layout: layout, World: before,
	}); err != nil {
		log.Info("route precheck layout", "position", before.Player.Position, "anchors", layout.Anchors)
		return fmt.Errorf("teleport trial route precheck: %w", err)
	}
	if restart {
		if err := preflightCtx.Err(); err != nil {
			return err
		}
		return runKlaraRestartTrial(ctx, log, proc, probe, ctrl, window, ticker.C, before, cast, false, false)
	}
	if !cycle && !chest && !harvest {
		if err := preflightCtx.Err(); err != nil {
			return err
		}
	}
	if simulateMiss {
		if maximum := klaraTrialLifeMaximum(before.Player.MaxHP); maximum == 0 || before.Player.HP < maximum {
			return fmt.Errorf("simulated Teleport failure requires full life at the waypoint")
		}
		failure := fmt.Errorf("simulated unconfirmed landing: %w", errKlaraHarvestTeleport)
		log.Info("simulating Teleport failure at Lower Kurast waypoint", "position", before.Player.Position)
		// Recovery returns the original cause after a successful re-entry.
		// Only this diagnostic treats the injected cause as expected.
		if err := recoverKlaraHarvest(ctx, log, proc, probe, ctrl, window, ticker.C, failure, false, nil); err != failure {
			return err
		}
		return nil
	}
	var picked []world.Item
	stashRecoveredRunes := func() error {
		if len(picked) == 0 {
			return nil
		}
		spawn := world.FromSnapshot(probe.Snapshot())
		if err := runKlaraStashHandoff(ctx, log, townRoute, proc, probe, ctrl, ticker.C, spawn, cast, picked); err != nil {
			if nextSpawn {
				return recoverKlaraHarvest(ctx, log, proc, probe, ctrl, window, ticker.C, err, true, nil)
			}
			return err
		}
		if !nextSpawn {
			return nil
		}
		return runKlaraRestartTrial(ctx, log, proc, probe, ctrl, window, ticker.C, world.FromSnapshot(probe.Snapshot()), cast, false, false)
	}
	if harvest {
		err := runKlaraChestRoute(routeCtx, log, proc, probe, ctrl, window, ticker.C, before, points, harvestChests, harvestApproaches, 0, false, &picked)
		err = klaraProgressFailure(routeCtx, err)
		stopProgress()
		if err != nil {
			return recoverKlaraHarvest(ctx, log, proc, probe, ctrl, window, ticker.C, err, nextSpawn, stashRecoveredRunes)
		}
	} else {
		if err := runKlaraTeleportMovement(ctx, log, proc, probe, ctrl, window, ticker.C, before, points, cast, movementOnly, false); err != nil {
			return err
		}
	}
	if chest {
		return runKlaraChestTrial(ctx, log, proc, probe, ctrl, ticker.C, 1, klaraChestPositions[0], nil)
	}
	if cycle || harvest {
		before = world.FromSnapshot(probe.Snapshot())
		if err := verifyKlaraTeleportTrialState(before); err != nil {
			if harvest {
				return recoverKlaraHarvest(ctx, log, proc, probe, ctrl, window, ticker.C, err, nextSpawn, stashRecoveredRunes)
			}
			return err
		}
		if err := runKlaraRestartTrial(ctx, log, proc, probe, ctrl, window, ticker.C, before, cast, false, false); err != nil {
			return err
		}
		if harvest && len(picked) > 0 {
			return stashRecoveredRunes()
		}
		if harvest {
			log.Info("harvest completed without runes to deposit")
		}
	}
	return nil
}

var (
	errKlaraHarvestTeleport = errors.New("harvest Teleport failed")
	errKlaraLifeGuard       = errors.New("Lower Kurast life guard")
)

func recoverKlaraHarvest(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, window input.WindowInfo, ticks <-chan time.Time, failure error, nextSpawn bool, afterReentry func() error,
) error {
	recovery := world.FromSnapshot(probe.Snapshot())
	// Wait out a transient incomplete read before attempting input. A known
	// wrong character, difficulty, map, or death cannot authorize recovery.
	readCtx, stopRead := context.WithTimeout(ctx, klaraProgressTimeout)
	defer stopRead()
	for klaraRecoveryReadIncomplete(recovery) {
		select {
		case <-readCtx.Done():
			return errors.Join(failure, fmt.Errorf("harvest recovery could not verify the session: %w", readCtx.Err()))
		case <-ticks:
			if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
				return errors.Join(failure, fmt.Errorf("harvest recovery lost Diablo focus or process"))
			}
			recovery = world.FromSnapshot(probe.Snapshot())
		}
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(failure, err)
	}
	if len(recovery.ItemsByLocation(world.ItemLocationCursor)) != 0 {
		return errors.Join(failure, fmt.Errorf("harvest recovery stopped because an item is on the cursor"))
	}
	if nextSpawn && recovery.Area.ID == world.KurastDocks {
		if err := runKlaraRestartTrial(ctx, log, proc, probe, ctrl, window, ticks, recovery, true, true, false); err != nil {
			return errors.Join(failure, fmt.Errorf("harvest town recovery: %w", err))
		}
		log.Info("harvest failure verified fresh Hell session at town spawn", "cause", failure)
		if result := harvestResult(ctx); result != nil {
			result.Recovered = true
		}
		return failure
	}
	return finishKlaraHarvestFailure(recovery, failure, func(reenter bool) error {
		reenter = reenter || nextSpawn
		if err := runKlaraRestartTrial(ctx, log, proc, probe, ctrl, window, ticks, recovery, true, true, !reenter); err != nil {
			return err
		}
		if reenter {
			if afterReentry != nil {
				if err := afterReentry(); err != nil {
					return fmt.Errorf("stash runes from interrupted harvest: %w", err)
				}
			}
			log.Info("harvest failure verified fresh Hell session at town spawn", "cause", failure)
			if result := harvestResult(ctx); result != nil {
				result.Recovered = true
			}
		}
		return nil
	})
}

func klaraRecoveryReadIncomplete(state world.State) bool {
	id := state.Identity
	if (id.Valid && !strings.EqualFold(id.CharacterName, "Klara")) ||
		(id.DifficultyKnown && id.Difficulty != offlineHellDifficultyValue) ||
		(id.MapSeedKnown && id.MapSeed != klaraLowerKurastMapSeed) {
		return false
	}
	return !state.Valid || !id.Valid || !id.DifficultyKnown || !id.MapSeedKnown ||
		!state.UI.WaypointOpenKnown || !state.UI.CharacterOpenKnown
}

func finishKlaraHarvestFailure(recovery world.State, failure error, recoverSession func(reenter bool) error) error {
	check := recovery
	check.UI.QuitMenuOpen = false
	// After death or an unreadable identity, Escape may dismiss a death screen.
	// Only a verified living character can authorize recovery input.
	if recovery.Player.HP == 0 || verifyKlaraTrialIdentity(check, world.LowerKurast) != nil || check.UI.WaypointOpen {
		return errors.Join(failure, fmt.Errorf("harvest recovery stopped without input because a living Klara session could not be verified"))
	}
	reenter := errors.Is(failure, errKlaraHarvestTeleport) && !errors.Is(failure, errKlaraLifeGuard)
	if err := recoverSession(reenter); err != nil {
		return errors.Join(failure, fmt.Errorf("harvest recovery: %w", err))
	}
	return failure
}

func runKlaraTeleportMovement(ctx context.Context, log *slog.Logger, proc *process.Service, probe *memory.ProbeReader,
	ctrl *input.Controller, window input.WindowInfo, ticks <-chan time.Time, before world.State, points []pathing.RoutePoint,
	cast, movementOnly, harvest bool,
) error {
	projector := pathing.DefaultConfig().Projector()
	// The first fullscreen cast landed at approximately two thirds of its
	// intended tile displacement. Scale the 720p tile dimensions for the next
	// trial while keeping the production projector unchanged.
	projector.TileWidth *= float64(window.ClientWidth) / 1280
	projector.TileHeight *= float64(window.ClientHeight) / 720
	runCtx, stopRun := context.WithTimeout(ctx, 75*time.Second)
	defer stopRun()
	position := before.Player.Position
	hops := 0
	var nextCastAt time.Time
	for _, point := range points {
		destination := world.Position{X: point.X, Y: point.Y}
		aim := destination
		corrected := false
		for world.Distance(position, destination) > 5 {
			if hops >= 24 {
				return fmt.Errorf("teleport trial exceeded its 24-hop budget")
			}
			if err := runCtx.Err(); err != nil {
				return err
			}
			if cast {
				// Memory can confirm the landing before the cast animation
				// finishes. Keep the next click out of that recovery window.
				for time.Now().Before(nextCastAt) {
					select {
					case <-runCtx.Done():
						return runCtx.Err()
					case <-ticks:
					}
					if harvest {
						if err := verifyKlaraTeleportTrialState(world.FromSnapshot(probe.Snapshot())); err != nil {
							return err
						}
					}
				}
				if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
					return fmt.Errorf("teleport trial lost process or focus before a click")
				}
				var fresh world.State
				for sample := 0; ; sample++ {
					fresh = world.FromSnapshot(probe.Snapshot())
					err := verifyKlaraTeleportTrialState(fresh)
					if err == nil {
						break
					}
					if !errors.Is(err, errKlaraTrialUIUnknown) || sample == 2 {
						return err
					}
					select {
					case <-runCtx.Done():
						return runCtx.Err()
					case <-ticks:
					}
					if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
						return fmt.Errorf("teleport trial lost process or focus during UI resampling")
					}
				}
				if world.Distance(fresh.Player.Position, position) > 2 {
					return fmt.Errorf("teleport trial detected unexpected movement before a click")
				}
				position = fresh.Player.Position
			}
			target, x, y, err := planKlaraTeleportHop(projector, window, position, aim, movementOnly)
			if err != nil {
				return err
			}
			hops++
			log.Info("teleport trial hop", "cast", cast, "hop", hops, "from", position, "target", target, "client_x", x, "client_y", y)
			if !cast {
				position = target
				continue
			}
			if err := runCtx.Err(); err != nil {
				return err
			}
			if err := ctrl.ClickAtAfterMove(runCtx, x, y, input.MouseRight, 150*time.Millisecond); err != nil {
				return fmt.Errorf("teleport trial click %d: %w", hops, err)
			}
			nextCastAt = time.Now().Add(500 * time.Millisecond)
			observation := 3 * time.Second
			if harvest {
				observation = 1250 * time.Millisecond
			}
			landing, err := observeKlaraTeleport(runCtx, ticks, position, target, aim, observation, func() (world.State, error) {
				if !ctrl.Foreground() || proc.Poll().State != process.StateAttached {
					return world.State{}, fmt.Errorf("teleport trial lost the game process or focus after the click")
				}
				state := world.FromSnapshot(probe.Snapshot())
				return state, verifyKlaraTeleportTrialState(state)
			})
			if err != nil {
				// A short landing can establish a new origin for one correction.
				// The next hop rechecks the fresh position before sending input.
				if harvest || !movementOnly || corrected || !errors.Is(err, context.DeadlineExceeded) || runCtx.Err() != nil ||
					landing == (world.Position{}) {
					return err
				}
				if landing == position && world.Distance(position, target) >= 14 {
					// Try one nearer point on this leg when a long cast sent
					// no movement. Never repeat the same unconfirmed click.
					aim = world.Position{X: uint32((uint64(position.X) + uint64(target.X)) / 2),
						Y: uint32((uint64(position.Y) + uint64(target.Y)) / 2)}
				} else if world.Distance(landing, destination)+2 > world.Distance(position, destination) {
					return err
				}
				log.Info("teleport trial correcting unconfirmed landing", "from", position, "observed", landing, "aim", aim, "destination", destination)
				position = landing
				corrected = true
				continue
			}
			position = landing
			aim = destination
			log.Info("teleport trial arrival confirmed", "hop", hops, "position", position, "target", target)
			markKlaraProgress(ctx)
		}
	}
	log.Info("teleport trial completed", "cast", cast, "hops", hops, "position", position)
	return nil
}

var klaraChestPositions = [...]world.Position{{X: 5852, Y: 2977}, {X: 5867, Y: 2972}, {X: 5900, Y: 2932},
	{X: 5852, Y: 2857}, {X: 5867, Y: 2852}, {X: 5900, Y: 2812}}

func verifyKlaraChestStops(points []pathing.RoutePoint) error {
	chests := klaraChestPositions
	next := 0
	for _, point := range points {
		if next < len(chests) && world.Distance(world.Position{X: point.X, Y: point.Y}, chests[next]) <= 7 {
			next++
		}
	}
	last := points[len(points)-1]
	if next != len(chests) || world.Distance(world.Position{X: last.X, Y: last.Y}, chests[len(chests)-1]) > 7 {
		return fmt.Errorf("movement trial requires all six chest stops in order and an endpoint at chest six")
	}
	return nil
}

func planKlaraTeleportHop(projector pathing.RelativeProjector, window input.WindowInfo, from, destination world.Position, split bool) (world.Position, int, int, error) {
	target := destination
	for {
		distance := world.Distance(from, target)
		if distance <= 5 {
			break
		}
		x, y, ok := projector.Project(from, target, window)
		cx, cy := pathing.ClampTeleportClientPoint(x, y, window)
		inside := !split || (x >= 64 && x < window.ClientWidth-64 && y >= 64 && y < window.ClientHeight-100)
		if ok && cx == x && cy == y && distance <= 30 && inside {
			return target, x, y, nil
		}
		if !split {
			break
		}
		target = world.Position{X: min(from.X, target.X) + max(from.X, target.X)/2 - min(from.X, target.X)/2,
			Y: min(from.Y, target.Y) + max(from.Y, target.Y)/2 - min(from.Y, target.Y)/2}
	}
	return world.Position{}, 0, 0, fmt.Errorf("teleport trial could not project a bounded hop to %v", destination)
}

func observeKlaraTeleport(ctx context.Context, tick <-chan time.Time, from, target, destination world.Position, timeout time.Duration, read func() (world.State, error)) (world.Position, error) {
	observeCtx, finish := context.WithTimeout(ctx, timeout)
	defer finish()
	last := from
	uiUnverified := false
	for {
		select {
		case <-observeCtx.Done():
			if uiUnverified {
				return world.Position{}, errKlaraTrialUIUnknown
			}
			return last, fmt.Errorf("teleport trial arrival unconfirmed from %v toward %v, last observed %v: %w", from, target, last, observeCtx.Err())
		case <-tick:
		}
		state, err := read()
		if errors.Is(err, errKlaraTrialUIUnknown) {
			uiUnverified = true
			continue
		}
		if err != nil {
			return world.Position{}, err
		}
		uiUnverified = false
		last = state.Player.Position
		// A split hop can overshoot its intermediate target and still reach
		// the recorded route point with the same arrival tolerance.
		if last != from && (world.Distance(last, target) <= 5 || world.Distance(last, destination) <= 5) {
			return last, nil
		}
	}
}

func verifyKlaraTeleportTrialState(state world.State) error {
	if err := verifyKlaraTrialIdentity(state, world.LowerKurast); err != nil {
		return err
	}
	// End the isolated route before a low-life character spends several
	// seconds waiting on movement, a chest, or a rune under enemy pressure.
	const exitLifePercent = 80
	state.Player.MaxHP = klaraTrialLifeMaximum(state.Player.MaxHP)
	if state.Player.MaxHP == 0 || state.Player.HPPercent() < exitLifePercent {
		return fmt.Errorf("%w: %d/%d life, require at least %d%%", errKlaraLifeGuard, state.Player.HP, state.Player.MaxHP, exitLifePercent)
	}
	if state.Player.RightSkillID != memory.SkillTeleport {
		return fmt.Errorf("teleport trial requires Teleport selected on right-click")
	}
	if state.UI.WaypointOpen {
		return fmt.Errorf("teleport trial requires a closed waypoint panel")
	}
	return nil
}

var errKlaraTrialUIUnknown = errors.New("trial could not verify the waypoint or character panel state")

func verifyKlaraTrialIdentity(state world.State, area world.AreaID) error {
	id, ui := state.Identity, state.UI
	if !state.Valid || state.Phase != world.GamePhaseInGame || state.Area.ID != area ||
		!id.Valid || !strings.EqualFold(id.CharacterName, "Klara") || id.Class != world.CharacterClassSorceress ||
		!id.DifficultyKnown || id.Difficulty != offlineHellDifficultyValue ||
		!id.MapSeedKnown || id.MapSeed != klaraLowerKurastMapSeed {
		return fmt.Errorf("trial could not verify Klara, Hell, expected area, and map seed")
	}
	if ui.CharacterOpen || ui.QuitMenuOpen || ui.InventoryOpen || ui.StashOpen || ui.NPCInteractOpen || ui.NPCShopOpen || ui.CubeOpen {
		return fmt.Errorf("trial found a blocking panel (character=%t pause=%t inventory=%t stash=%t npc=%t shop=%t cube=%t)",
			ui.CharacterOpen, ui.QuitMenuOpen, ui.InventoryOpen, ui.StashOpen, ui.NPCInteractOpen, ui.NPCShopOpen, ui.CubeOpen)
	}
	if !ui.WaypointOpenKnown || !ui.CharacterOpenKnown {
		return fmt.Errorf("%w (waypoint known=%t character known=%t)", errKlaraTrialUIUnknown, ui.WaypointOpenKnown, ui.CharacterOpenKnown)
	}
	return nil
}
