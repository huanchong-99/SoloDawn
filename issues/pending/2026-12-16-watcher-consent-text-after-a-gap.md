### 2026-12-16 · limitation · After the AI's computer lost its home, a watcher reads that the consent is needed

- Symptom: the owner confirmed a request to watch, then the AI's computer lost its home and came back while the takeover went on. Until the watcher's page has reached that computer again, its bar says "The owner's consent is needed" and offers to ask, though the computer still holds the grant and the watch then opens by itself.
- Cause: the home writes a new `since` whenever the state of the AI changes (`internal/home/cmd_hostev.go:184`, `hevUpdatedAI`), so `offline` and back looks like a new takeover, and the page counts a consent only for the takeover it was given in (`watchRequest` in `web/src/components/watch/watch.svelte.ts`, `planning/contracts/step-2/watch-team.md` section 1). Read in the code, not seen on a real node.
- Status: open. It needs the home to keep the `since` of a takeover that outlived the gap; the page cannot tell the two apart.
