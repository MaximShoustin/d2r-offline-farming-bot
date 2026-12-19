# Dashboard Lower Kurast jobs

## Goal

Let the operator save and run a Lower Kurast farming batch from the desktop Dashboard, then review its results in History. The desktop should provide the workflow currently exercised through the isolated Klara harvest.

## Operator flow

1. Select **Add job** in the Dashboard jobs list.
2. Choose **Lower Kurast**, enter the number of attempts, and optionally enter a title. **Save** creates a ready job. A blank title displays as **Lower Kurast**.
3. Select **Run** on the saved job. The Dashboard shows a five-second countdown so the operator can focus D2R. The operator can cancel during the countdown.
4. At the end of the countdown, start only if the game and route pass the existing Klara harvest checks. If the game is unready, show why and return the job to Ready so the operator can retry.
5. While running, show attempts processed out of the requested total, completions, and failures. Keep the existing stop behavior available.
6. In **History**, open the job to see aggregate results and each attempt's outcome.

## Scope

- Lower Kurast only, using Klara's verified offline Hell route on D2R 3.4.95032 at players 7.
- A job counts attempts. A safely recovered failure consumes one attempt and the job continues. Death or unverified recovery stops the job and preserves results collected so far.
- Preserve the tested 70% life guard, rune pickup and verified deposits, and regular-key refill rules.
- Saved jobs and recorded results survive a desktop restart. An interrupted job shows its partial results and requires an explicit new start decision.
- One job can count down or run at a time. A job and the existing farming queue cannot control D2R concurrently.
- Scheduling, other routes, adjustable difficulty or player count, and changes to the existing farming logic are outside this scope.

## Acceptance criteria

- The Dashboard shows saved job titles, attempt counts, and states. Saving a job requires a positive whole number of attempts and supports a 100-attempt job.
- Saving and canceling a dialog send no game input. The job is still visible after reloading the Dashboard.
- **Run** shows a five-second countdown. Canceling the countdown sends no input. An unready game yields an actionable message and no farming input. A ready game starts the validated route.
- The job reports progress and stops at the requested attempt count. It continues after a verified safe recovery. A stop request, death, or unverified recovery prevents another attempt.
- History shows the job title, timestamps, requested and processed attempts, completions and failures, elapsed time, chests opened, keys picked up, runes collected by name, and verified rune deposits. Each recorded failure has its reason. Partial results remain visible after stopping or reopening the app.
- Verify one UI-started attempt, then a five-attempt job with recovery and a stop check before a large batch.
