### 2026-12-17 · bug · the brief card shows the day of the model lookup as a time of today

- Symptom: at 10:07, in a zone seven hours ahead of UTC, a brief card said that the models' notes were read online at 07:00.
- Cause: the secretary gives only a day, and `lookupAt` (`internal/host/tools_sec.go:369`) stores it as that day's midnight in UTC. `lookupText` in `web/src/components/brief/BriefCard.svelte` prints it with `shortWhen`, which takes it for a moment and names the local time of today's.
- Expected: the day alone, or the time at which the node made the brief.
- Status: resolved 2026-12-17 on branch `fix-small-ui`: the host follows `planning/contracts/board.md` 8.3, so the fault was the client's. `lookupDay` (`web/src/lib/when.ts`) reads `at` as a day: the UTC date of a named day, or the reader's own date when `at` equals the post's `ts` (no day named); the card shows that date and never a time (`web/src/lib/when.test.ts`, `web/src/components/brief/brief.test.ts`). The `lookup` row of `planning/contracts/messages.md` 2.1 now says that `at` is a day.
