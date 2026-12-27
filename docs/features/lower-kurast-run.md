# Lower-Kurast-Run

## Desktop jobs

In Dashboard, select **Add job**, enter the number of Lower Kurast attempts, and optionally give the job a title. Select **Run**, then focus D2R during the five-second countdown. Start from Klara's recorded Kurast Docks spawn on offline Hell with the waypoint panel closed. The job uses the verified route on D2R 3.4.95032 at players 7.

The Dashboard shows processed attempts and provides Edit for ready jobs, Cancel during the countdown, and Stop during the job. Edit updates the saved title and attempt count. An unready game returns the job to Ready. History shows saved job results, including attempts that recovered or stopped. A safely recovered run failure counts toward the requested attempts. The job cannot share game input with the legacy queue.

Use **Run** on any idle job to start a fresh batch. Open the three-dot menu to **Edit** its saved settings or **Delete** it from the Dashboard. Deletion is available when no job is active. Each execution retains its original title, attempt count, and results in History.

During the town walk and chest route, the job attempts a verified restart after 15 seconds without reaching a route point, confirming a Teleport landing, opening a chest, or picking up loot. Shorter action timeouts and the life guard still apply. Recovery polls incomplete game reads for up to 15 seconds and requires a living Klara on the expected Hell map before sending input.

Use the checkbox beside each rune in **Runes stash** to choose which runes Lower Kurast jobs collect. All runes are enabled by default. Choices are saved in `harvest-runes.json` under the desktop data root and apply to jobs started afterward, even when the stash counts are unavailable.

Use **Loot collection** to enable or disable rare rings, rare amulets, small charms, and grand charms for new jobs. All four are enabled by default. Both charm options include magic and unique items. Grand charms require three consecutive free cells in one column of the loot area and go to the Personal stash tab. History counts new charms observed near opened chests, including drops skipped during pickup.

Expand a job in History to see its start and finish times, completed and failed attempt totals, total attempt time, and counts for chests, keys, rare rings, and rare amulets. Runes collected are grouped by type for the whole job. The Dashboard shows the last verified Runes stash counts with a timestamp after the operator opens the Runes tab. Hover or focus a rune icon to see its name. [Diablo Wiki rune sheet](https://static.wikia.nocookie.net/diablo/images/d/db/Runes.jpg/revision/latest?cb=20150228111213)

The desktop data root holds the local route binding at `configs/harvest/klara/` with `lower-kurast.yaml`, `spawn-waypoint.yaml`, and `chests.json`. Job definitions and results are stored in `harvest-jobs.json`. Both the route binding and results are local files.

When fewer than 12 regular keys are verified in inventory, the harvest collects nearby keys from newly opened chests for the rest of that run, up to 36 total. It skips drops whose stack size cannot be verified or would put the total over 36. It checks that the inventory count increases, including when a pickup merges into an existing stack.

The Routes page can capture a replacement Lower Kurast map from the read-only game feed. Start beside the live waypoint with its panel closed. At each of the six superchests, stand next to it and use **Mark nearest chest**. Finish beside the sixth chest to export a draft containing the waypoint, movement points, and marked chest positions. The filename includes the waypoint coordinates.

Use `-harvest-capture <draft-json>` with `-harvest-once` and the matching reviewed route YAML. The trial checks that the draft and route describe the same waypoint, movement points, and Hell session before using the marked chest stops.

## Isolated Klara movement cycle

The harvest collects runes, replenishes regular keys, and picks up newly dropped rare rings, rare amulets, and magic or unique small charms within seven tiles. It confirms the item under the cursor before clicking and verifies the transfer to the Personal stash tab after the run. Job history tracks verified ring and amulet pickups separately.

Desktop jobs can reserve loot cells using the local `configs/harvest/klara/loot-cells.json` file. The `mask` is the empty-cell mask reported by the read-only stash probe, and `key_mask` identifies additional cells available only for key pickup. Bit zero is the top-left cell, and bits advance left to right across each row. With a mask configured, the job skips pickups whenever the game could place loot in a protected empty cell or merge keys into a protected stack. An empty key cell blocks ordinary pickup until it is occupied again. Stash transfers use only verified loot cells.

Dashboard jobs refill keys from chest drops before collecting other loot. If a key stack lands in a loot cell while a reserved key cell is empty, the job uses the Inventory hotkey (`I`) to open the panel, moves the stack into the reserved cell under the route's life guard, and verifies that Inventory is closed before resuming.

Use `d2r-teleport-trial -route configs/harvest/klara/lower-kurast.yaml -key-move -offline` with Klara's inventory open in Kurast Docks to preview one misplaced key-stack move. Add `-cast` to execute it. The trial verifies the key stack on the cursor before clicking the empty reserved cell, then checks its location and quantity.

Use `d2r-teleport-trial -route <lower-kurast-yaml> -town-walk <docks-yaml> -movement-cycle` to check the saved routes and the active Kurast Docks spawn. Add `-cast -offline` to execute one cycle on D2R 3.4.95032 with a 1920×1080 client. Start with Klara in offline Hell at the recorded Kurast Docks spawn and Teleport selected.

The trial walks to the town waypoint, verifies the Lower Kurast arrival and layout, and teleports to the six recorded chest approaches in order. It then saves and exits, selects Hell, and stops after verifying Klara and the original map seed at the Kurast Docks spawn. Each stage has a time limit. A failed verification stops the cycle. Chest interaction and loot handling are outside this trial.

Use `-first-chest` in place of `-movement-cycle` to stop at the first chest. The trial requires a closed superchest at the recorded position and a matching hover unit before clicking once. It verifies the same unit changes to open mode, then observes new nearby ground runes for two seconds. The trial ends at the chest and sends no pickup or restart input.

Use `-remaining-chests` with only the Lower Kurast route to resume beside the open first chest in the same verified Hell session. The trial follows the recorded approaches and repeats the one-click verification and rune observation for chests two through six. It stops at the first failed check or after chest six.

Use `-amn-pickup` with the Lower Kurast route to target the observed Amn Rune beside open chest six. The trial verifies that the ground rune is within reach, clicks once after the live hover matches the rune unit, and requires that same unit in inventory to report success.

Rune pickup taps Alt once per target to show ground labels using Klara’s Timed Show Items setting. It finds orange labels across the playable viewport and tries the closest candidates to the projected drop first. The chest scan includes newly visible runes within 16 tiles. The pickup has a two-second budget, a seven-tile interaction limit, and requires the exact rune hover ID before clicking.

Use `-docks-rune <code>` with the Lower Kurast route to test the same pickup in Kurast Docks. Drop one matching rune within seven tiles and close all panels. The input-disabled check verifies the target. With `-cast -offline`, the trial clicks only the matching rune and stops after that unit is confirmed in inventory.

With `-next-spawn`, a verified recovery that re-enters Hell deposits any runes confirmed before the interruption and returns to the Kurast Docks spawn. The Ormus stop tracks his current position, walks within four tiles, and then searches for the exact NPC hover ID before clicking.

Use `-stash-read` with the Lower Kurast route to inspect stash visibility and the Amn Rune in Klara’s inventory without sending game input. On 3.4.95032 the isolated probe also reads the active named stash tab and the stored Amn count. Automatic deposit remains pending.

Use `-amn-deposit` to preflight the isolated deposit trial. With `-cast -offline`, one Ctrl-click targets the Amn in calibrated inventory cell `(3, 3)` after verifying Runes is active and 25 Amn are stored. Success requires 26 stored Amn and removal of the selected unit from inventory.

Use `-stash-walk` with both route files to verify the approach from the Kurast Docks spawn. The live trial follows the recorded walk up to the stash approach, confirms the stash under the cursor, and clicks once. It stops after confirming the open stash and its active tab.

Add `-stash-rune <code>` to check the same stash handoff used by harvest with one existing inventory rune of that exact code. The trial starts at the verified town spawn and requires exactly one matching inventory rune. With input disabled it lists available inventory runes for choosing the test item.

Use `-select-runes` with the Lower Kurast route to test a single switch from the open Basic tab to Runes. The trial confirms the active tab from game data before and after the click.

Use `-harvest-once` with both route files to stage one bounded farming trial. It walks from the Kurast Docks spawn, opens the six recorded chests, confirms pickups of nearby new rune drops, and restarts once on Hell. With collected runes, it walks to the stash, confirms Runes is active, and deposits each pickup after verifying its inventory cell and storage capacity. Each transfer requires the stored count to increase by one and the selected rune to leave inventory. With no pickups, it stops at the town spawn.

When Klara is below full life, the harvest town walk stops for one hover-confirmed Ormus interaction at his live position. The trial skips the interaction when Klara starts and remains at full life. It checks full life before taking the waypoint and stops in town if a needed interaction cannot be verified.

Harvest verifies each Teleport landing within 1.25 seconds. A failed Teleport ends the attempt immediately. If Klara is still alive in the verified session, the trial saves and exits, re-enters Hell once, and stops at the verified town spawn. Other failed actions save and exit to the character screen. Death or an unverifiable session ends the trial without recovery input.

Lower Kurast movement and interaction checks monitor life while waiting for landings, chest confirmation, and rune pickup. Life below 80% or an unreadable maximum ends the attempt and triggers Save and Exit when Klara is still alive in the verified session.

In batch mode, a stuck town walk, failed chest or pickup interaction, or interrupted stash handoff triggers a guarded restart when Klara's current session can be verified. The next attempt starts from the verified Kurast Docks spawn on Hell. The batch stops if Klara dies or recovery cannot verify the game state.

A complete, stable read of the Runes tab can omit an empty rune slot. The harvest allows a first deposit in that case and requires the stored count to reach one and the selected rune to leave inventory.

## Überblick

`lower-kurast` farmt die Supertruhen an den Lagerfeuer-Hütten in Area 79. Es gibt keinen Boss und kein globales Route-Clear. Die gemeinsame Pipeline geht nach der gebundenen Einzelroute in `chest_sweep` statt `acquire_boss`. Rückkehr ist Act 3 wie Mephisto. Neu würfeln der Karte ist kein Produktweg: die Aufnahme gilt nur für die bestehende Offline-Karte des Charakters.

## Ort im Code

- **Paket:** `internal/tasks/`
- **Einstieg:** `cmd/d2rbot --run lower-kurast`
- **Wichtige Dateien:** `registry.go`, `chest_select.go`, `chest_sweep.go`, `run_pipeline.go`, `internal/app/chest_operate_adapter.go`, `internal/profile/hammerdin/strategy.go`, `internal/profile/necrobonespear/strategy.go`
- **Config:** `runs.definitions.lower-kurast`, `town.egress.act3`, Pickit-Default `[gems, lk-superchests]`
- **IDs:** Area 79 (`levels.txt`, `*StringName=Lower Kurast`); Objekte aus `objects.txt` Class `JungleChest` 181, `JungleChest2` 183, `ArmorStand1` 104, `WeaponRack2` 107; Stadt-Schlüssel `misc.txt` Code `key`

## Funktionalität

### Town, Schlüssel und Waypoint

Vor dem Handoff `lower-kurast` kauft Akara Stadt-Schlüssel, wenn der Inventarzähler unter 6 liegt. Ziel ist 12, Stückpreis 45 Gold. Gezählt werden persönliche Stapel mit Code `key` über Stat 70; unlesbare Quantity zählt als 0. `Uber` ist der etablierte D2R-Eigenname für Uber Tristram und die Schlüssel `pk1`–`pk3`; diese Uber-Schlüssel zählen nicht. Der Kauf bleibt Einzel-RMB. Live erhöht jeder Klick den Zähler um 2 und legt oft einen neuen 2er-Stapel an, statt einen vorhandenen 12er-Stapel zu füllen. Der Verifier stoppt, sobald die Summe das Ziel erreicht.

Ohne Schlüssel überspringt `chest_sweep` eine verschlossene Supertruhe mit `chest_locked_no_key` und beendet den Run deswegen nicht. Der produktive 0-Schlüssel-Lauf ist gestrichen, weil Town unter der Schwelle nachkauft.

Der Act-3-Waypoint wählt Lower Kurast (Tab `273,148`, Zeile 5 / `200,342` bei 1280×720) und erwartet Area 79.

### Route und Lagerfeuer

Aufnahme startet nur am LK-Wegpunkt. Der Vertragstext verlangt die Hüttenreihen bis zum Lagerfeuer: zwei rechteckige Hütten, darunter ein Feuer mit kurzer Mauer. Westliche Hütte zwei große Truhen, östliche eine; dieselben Hütten haben Rüstungs- und Waffengestell. Ein zweites Feuer derselben Anordnung darf mit aufgenommen werden. Truhen und Gestelle werden bei der Aufnahme nicht angeklickt. Ende per F9 in der Nähe der letzten Hüttengruppe.

Playback ist eine Teleport-Einzelroute in Area 79. `RequiresRouteClear()` bleibt `false`. Operate-on-sight hält die Wiedergabe erst, wenn die nächste geschlossene Hütten-Supertruhe höchstens 40 Kacheln entfernt ist. Nach dem Terminal räumt der Rest-Sweep ohne `Route.Hold`. Hover-Misses aus der Fahrt werden dort genau einmal freigegeben.

### Supertruhen und Gestelle

Nur `ObjectKindSuperChest` und `ObjectKindRack` der live belegten Klassen. Andere Act-3-Kisten bleiben unbekannt. Gestelle nur neben einer Supertruhe (Nähe 34/32 Kacheln, Extra-JungleChest 181 an der Westhütte darf mitlaufen). Gestelle auf dem Weg vor dem Feuer bleiben unberührt.

Der Klick zielt auf den Objektkörper (`anchor_offset_tiles` Default 2), nicht auf die Bodenkachel. Höchstens sechs Approach-Teleports. Mode bekannt: geschlossen klicken, geöffnet nicht erneut. Ein Retry ohne Mode-Änderung, dann Skip. Ohne lesbaren Mode wird die UnitID genau einmal bedient, anschließend als erledigt markiert und nur noch das Drop-Fenster ausgewertet. Telemetrie: `chest_opened`, `rack_operated`, `chest_skipped`, `rack_skipped`; keine Boss-Kills.

Verdeckt ein Monster-Hover die Objektsuche oder das Pickup, folgt genau ein lokaler, objektgebundener Clear im 12-Kachel-Kreis. Der Hammerdin setzt Blessed Hammer ein. Der Bone-Spear-Necro eröffnet sein Ziel einmal mit Amplify Damage und spammt danach Bone Spear wie beim Nihlathak-Trash-Clear. Sitzt der Hover auf einem Söldner oder einer Leiche, gilt der nächste lebende Gegner in dem Kreis. Ohne lebenden Gegner kein Kampf. Danach ein neuer Hover- bzw. Pickup-Versuch statt Teleport-Recovery. Beide Profile behalten `RequiresRouteClear() == false`; die gebundene Combat-Strategie ist nur für diesen lokalen Recovery-Pfad da.

### Loot und Rückkehr

Pickit-Default `[gems, lk-superchests]`: Pul bis Ber (`r21`–`r30`) sowie Elite-Unique und Elite-Set, `keep`. Nach jedem bestätigten Operate an einer Truhe oder einem Gestell wartet die Pipeline auf Drops und hebt Keep-Treffer auf. Danach setzt sie denselben Hütten-Cluster fort. Town Portal, Kurast Docks, Act-3-Egress, Rogue Encampment, Personal Stash. Bleibt der Charakter nach dem ersten Portal-Klick stabil in Lower Kurast, räumt die gemeinsame Portal-Recovery einmal Gegner im 12-Kachel-Kreis, teleportiert zum gepinnten Portal und klickt es erneut. Nur die Memory-bestätigten Kurast Docks schließen `wait_origin_town` erfolgreich ab.

## Datenmodell

- `RunIDLowerKurast` — `lower-kurast`
- `RunCapabilityChestSweep` — ersetzt Boss-Acquire; Fake-NPC unzulässig
- `RecordingTerminalEndpoint` — Area 79, Maximaldistanz 60
- `ReturnOrigin` — `act3`
- `world.JungleChestID` / `JungleChest2ID` / `ArmorStand1ID` / `WeaponRack2ID`
- `town.KeyRestockThreshold` 6, `KeyRestockTarget` 12, `KeyItemCode` `key`

## Operator / CLI

```powershell
go run ./cmd/d2rbot --run lower-kurast --probe --verbose
go run ./cmd/d2rbot --run lower-kurast --phase boss --probe --verbose
go run ./cmd/d2rbot --town-test waypoint:lower_kurast
```

`--phase boss` ist hier `precheck -> chest_sweep` und startet in Area 79. Vollständiger Lauf verlangt Act-1-Town, Akara-Shop, LK-Wegpunkt, gebundene Route und Act-3-Egress. Isoliertes `--object-inspect` bleibt die Diagnose vor Produkt-IDs.

## Live-Gate

**Status:** Phase 23 Gates 23.0–23.9 sind am 20.08.2026 abgeschlossen. Der 0-Schlüssel-Lauf ist gestrichen.

Session `session-20260820t183916999999999z-a7b983e6`, MrHammer Hell, Route `lower-kurast-mrhammer-d48622a56f`, Seed `466817790`. Fünf produktive Läufe endeten jeweils mit `run_completed`: vier Supertruhen (181/183) und die beiden Hüttengestelle (107 und 104), keine `chest_skipped`, kein lokaler Clear. Run 4 kaufte bei Akara nach (`current_count` 5, Schwelle 6, `verified_final_count` 12). Pickit-Treffer gingen in den Stash. Session-Ende per Stop (`game_start_failed`) zählt nicht gegen das Gate.

## Abhängigkeiten

- `internal/pathing` — `WaypointTargetLowerKurast`
- `internal/town` — `RestockKey`, Act-3-Egress
- `internal/loot` — Profilkette `gems` + `lk-superchests`
- `internal/world` — Objektkatalog aus `.tmp/d2r-excel/objects.txt`

## Verwandte Features

- [Task Runner](task-runner.md)
- [Run Registry](run-registry.md)
- [Town Services](town-services.md)
- [Paladin „Hammerdin“](hammerdin.md)
- [Objekt-Inspect](object-inspect.md)
- [Pickit-Profile und Assignments](pickit-profiles.md)
- [Mephisto-Run](mephisto-run.md)

---
*Zuletzt aktualisiert: 2026-08-22*
