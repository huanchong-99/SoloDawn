### 2026-12-17 · bug · the brief card shows the day of the model lookup as a time of today

- Symptom: at 10:07, in a zone seven hours ahead of UTC, a brief card said that the models' notes were read online at 07:00.
- Cause: the secretary gives only a day, and `lookupAt` (`internal/host/tools_sec.go:369`) stores it as that day's midnight in UTC. `lookupText` in `web/src/components/brief/BriefCard.svelte` prints it with `shortWhen`, which takes it for a moment and names the local time of today's.
- Expected: the day alone, or the time at which the node made the brief.
- Status: open
