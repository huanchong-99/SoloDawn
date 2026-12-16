### 2026-12-16 · bug · A white strip at the right edge of the terminal in the light theme

- Symptom: in the light theme, with scroll bars that take up space (macOS "always", a mouse attached, Windows, Linux), the dark terminal of `#/terminal/<g>/<member>` ends in a light strip 15 px wide. Seen in Chromium in the demo; the dark theme shows none.
- Cause: xterm's `.xterm-viewport` has `overflow-y: scroll` and inherits the page's `color-scheme`, so its scroll bar is drawn light. The terminal is dark in both themes, and `.term` in `web/src/routes/Terminal.svelte` sets no `color-scheme` of its own.
- Status: open. `color-scheme: dark` on `.term` should remove it; not tried.
