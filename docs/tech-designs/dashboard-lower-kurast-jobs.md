# Dashboard Lower Kurast jobs

[Approved requirements](../prds/dashboard-lower-kurast-jobs.md)

## Entry point and ownership

Dashboard renders a Jobs panel with Add job, a dialog for route, title, and attempt count, and a Run action for ready jobs. Lower Kurast is the only route choice. History renders a **Jobs** section with selectable job results and attempt details. Keep the existing History run views available.

React reads the job list through the loopback API. The desktop Go core owns persistence, countdown, readiness, and execution. A reload reconnects to the existing job. The renderer never runs shell commands or sends game input.

| Layer | Responsibility |
| --- | --- |
| Dashboard and History | Render saved jobs, show countdown and progress, submit operator actions, display results and failure reasons |
| Local API | Validate requests, authorize mutations with the existing control token, map action errors, return server-owned job state |
| Application job service | Own the one active job, coordinate exclusive game input, run attempts sequentially, and commit state transitions |
| Harvest runner | Perform validated preflight and one existing Klara harvest, reporting typed milestones, outcome, and recovery |
| Job store | Persist drafts and job results under the desktop data root using atomic replacement |

## API and records

Add list/create at `/api/v1/jobs` and explicit start and stop mutations at `/api/v1/jobs/{job_id}/start` and `/api/v1/jobs/{job_id}/stop`. Update OpenAPI and regenerate the TypeScript client. The list includes current and terminal jobs so the Dashboard and History use the same authoritative data.

| Field | Source and handling |
| --- | --- |
| Job ID | Server-generated unique ID. Start and stop address this ID. |
| Route | API accepts only `lower-kurast`. The application resolves a trusted route binding. |
| Title | Optional trimmed text. Default display title is Lower Kurast. |
| Requested attempts | Positive integer validated on the server. The UI accepts at least 100 and 200. |
| State and countdown deadline | Server-owned. The UI displays the remaining time from the deadline. |
| Timestamps and outcome | Server records the accepted start, first attempt, terminal time, and job-level stop reason when applicable. |
| Attempt record | Attempt number, timestamps or duration, terminal outcome, recovery result, failure reason, chests opened, keys collected, rune codes picked up, and verified deposit codes. |

Display rune names through the existing item catalog. Aggregate the job summary from persisted attempt records, preserving the distinction between a pickup and a verified deposit. Keep job results linked to the job ID and visible under History regardless of the existing route-run filters. Existing route-run export and deletion retain their current scope and wording must make that scope clear.

Persist a newly created job before acknowledging Save. Commit each terminal attempt and the final job state. After a desktop restart, resolve an incomplete countdown or run as interrupted while retaining all committed results. Never automatically resume input on startup. Keep job definitions and records in the same atomic store for the initial implementation.

## Lifecycle and input ownership

1. **Ready → Countdown.** Start claims the sole input workflow slot before recording a five-second deadline. Reject duplicate starts and conflicts with the legacy queue or an active input workflow. The server owns the timer and its cancellation. A cancel before the deadline returns the job to Ready.
2. **Countdown → Running.** After five seconds, check foreground focus, a readable exact build, the 1920×1080 window, and the current Klara/Hell/route binding using the existing harvest checks. Accept only the verified start states supported by the harvest. Reject a missing route file, unreadable state, inactive D2R, or a mismatched character, difficulty, or map with a useful message and no game input. Return the job to Ready without spending an attempt.
3. **Running → Next attempt.** Start an attempt only while holding the workflow slot. Record a typed result after the existing harvest and recovery finish. Continue after a successful run or a failure with a verified safe restart. Use explicit recovery evidence from the runner. A log message or process exit code alone cannot authorize the next attempt. Verify game readiness again on the next start boundary.
4. **Running → Completed or Stopped.** A completed batch reached its attempt limit. An operator stop, death, unverified recovery, lost input ownership, or persistence error stops the batch and prevents the next attempt. A stop during gameplay cancels the active attempt through the existing cancellation path. Stop and shutdown wait for the active input path to unwind before releasing ownership. Retain partial results and show the terminal reason.

## Reuse and route binding

Extract a narrow single-harvest entry point from `RunKlaraTeleportTrial` in `internal/app`. Keep the CLI calling the same execution path. Separate input-disabled validation from execution so an unready game cannot receive input after the countdown. Expose chest confirmation, key pickup deltas, rune pickups, deposits, and recovery as typed observations in the harvest path. Preserve the tested 70% life cutoff and key refill limits.

Load the validated Lower Kurast route, marked chest capture, and Kurast Docks walk from a data-root-owned binding. Provision the existing reviewed captures locally for live acceptance. Resolve paths inside the data root and validate the character, game version, Hell difficulty, and map seed against the route contracts. The core receives only the route ID from the UI. It does not accept arbitrary paths or depend on developer `.tmp` filenames.

Treat this route as a narrow capability for D2R 3.4.95032. Keep the general farming compatibility gate in place. Existing input-producing endpoints and the new job start must share the same ownership check. Read-only game feed and History requests can continue during a job.

## Verification

- Go checks for invalid attempt counts, atomic save/reload, concurrent starts, cancellation during countdown, unready preflight with zero input, recovery-based continuation, and stopping at the requested limit.
- API and UI checks for the Add job dialog, persisted list, server countdown, cancel/stop, readiness feedback, and History summary and attempt detail. Verify schema and generated client agree.
- Validate one UI-started attempt against Klara's verified route. Then use a five-attempt job to check safe recovery and stop behavior. Keep the 100-attempt live batch for subsequent operator acceptance.
