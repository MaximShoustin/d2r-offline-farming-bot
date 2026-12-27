# AF delivery workflow for Codex

Use `$af-ship <feature description>` to start a feature for the D2R Offline Farming Bot. Use `$af-ship --prd <source>` or `$af-ship --tech-design <source>` to start from existing work. Use `$af-quiz-me project` for a quiz based on the feature docs or `$af-quiz-me <source>` for one based on a technical design.

## Delivery phases

1. **Requirements (Alice).** Read the relevant feature docs and request. Capture the goal, scope, excluded cases, and verifiable acceptance criteria. Save new requirements to `docs/prds/<slug>.md` and wait for approval. Use a supplied PRD as the starting point and resolve product decisions that affect the design. For a supplied technical design, derive the requirements and acceptance criteria from it.
2. **Research (Bob) and contracts (Erin).** Resolve open platform, version, and API questions using primary sources and local evidence. Save durable findings in `docs/research/` when useful. For changes to configuration, storage formats, or the core API, trace affected fields to their consumers and specify ownership, missing values, and error cases. Use the existing OpenAPI schema and generated types for HTTP contracts. Add a field map to the design when it helps implementation.
3. **Technical design (Dave).** Map acceptance criteria to the affected modules and checks. Record data flow, failures, and compatibility decisions in `docs/tech-designs/<slug>.md`. Review the design against the requirements and resolve concrete gaps. Submit a new or substantially revised design for approval. A supplied design that is ready to implement can be used directly.
4. **Implementation and acceptance (Dave and Alice).** Implement the approved scope. Check the changes against each acceptance criterion and run the smallest relevant checks under `AGENTS.md`. Use existing diagnosis, design, and testing skills where applicable. Ask the user to resolve outstanding product decisions.
5. **Handoff.** Update feature docs, the index, and the changelog as required by `AGENTS.md`. Use the repository's existing file names and directories. Report which criteria were met, which checks ran, and what remains open.

Codex uses the roles as review perspectives within one session. Follow `AGENTS.md` for Go, Electron, the local core API, D2R data sources, and releases. For GitHub issues, follow the [repository's issue tracker guide](issue-tracker.md). External changes, commits, and releases require explicit authorization.

## Roles and entry points

Read the relevant role instructions for each phase. You can also invoke a role directly in Codex.

| Skill | Use it to |
| --- | --- |
| [`$af-ship-orch`](../../.agents/skills/af-ship-orch/SKILL.md) | Coordinate phases and handoffs |
| [`$alice-pm`](../../.agents/skills/alice-pm/SKILL.md) | Review requirements and acceptance evidence |
| [`$bob-d2r-researcher`](../../.agents/skills/bob-d2r-researcher/SKILL.md) | Research version and platform questions |
| [`$erin-d2r-analyst`](../../.agents/skills/erin-d2r-analyst/SKILL.md) | Trace fields, data sources, and contracts |
| [`$dave-d2r-engineer`](../../.agents/skills/dave-d2r-engineer/SKILL.md) | Design, implement, and maintain features |
| [`$af-ship-from-prd`](../../.agents/skills/af-ship-from-prd/SKILL.md) or [`$af-ship-from-tech-design`](../../.agents/skills/af-ship-from-tech-design/SKILL.md) | Start from an existing specification |
| [`$af-generate-feature-catalog`](../../.agents/skills/af-generate-feature-catalog/SKILL.md) | Check the feature index against the code |
| [`$af-generate-issue-cases`](../../.agents/skills/af-generate-issue-cases/SKILL.md) | Document confirmed regressions |

## Maintenance

Handle small fixes that restore existing behavior, test-only changes, comment edits, and internal refactors directly. Use the feature workflow for new acceptance criteria or substantial changes to operator behavior, architecture, or public contracts.
