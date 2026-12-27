# Offline farming with Lightning Sorceress on D2R 3.4.95032

## Goal

The Lightning Sorceress can repeat a rune-farming run in Lower Kurast on D2R `3.4.95032`, on Hell at `/players 7`. The run starts from the Lower Kurast waypoint and opens six superchests across the two nearby campfire clusters on the operator's existing map. During the rollout, the desktop app shows which features are ready and lets the operator inspect game state before the bot sends input.

## Scope and acceptance criteria

| Phase | Behavior | Acceptance criteria |
| --- | --- | --- |
| 1. Desktop UI | Keep actions that require unsupported capabilities visible and disabled. Label them **Not supported yet**. Game state, settings, history, and diagnostics remain available. | On `3.4.95032`, the UI identifies available read-only features and disabled actions. The core API also rejects those actions. |
| 2. Read-only integration | Validate player state, position, area, relevant entities, inventory, and required UI state on the new build. Use Game state to inspect the results. | Coordinates and inventory data match an offline game. A manual move and pickup appear in the feed. Missing or inconsistent reads keep actions disabled. |
| 3. Input and farming | Support Lightning Sorceress as the sole farming build. Remove Necromancer, Paladin, and Blizzard Sorceress from selection, setup, configuration, and automation. Enable Lower Kurast after validating its reads and input. | On Hell at `/players 7`, the Sorceress reaches both campfires, opens the confirmed superchests, picks up every rune tier when present, and safely returns and repeats. No routine combat clear is required. Pause, stop, and recovery work during the run. |

## Boundaries

- The bot controls D2R through keyboard and mouse. It treats process memory, installation files, and saves as read-only.
- Existing configurations that reference removed profiles cannot start runs or send input. Existing saves and run history remain intact.
- Capabilities that still need validation on `3.4.95032` stay disabled.
- Lower Kurast is the only route in scope for this rollout. Other routes stay unavailable on this build during this rollout.

## Open decisions

- Which Lightning build should the bot use, including its main attack and bindings?
