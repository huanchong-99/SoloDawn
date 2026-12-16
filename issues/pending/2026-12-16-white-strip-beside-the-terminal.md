### 2026-12-16 · bug · A white strip at the right edge of the terminal in the light theme

- Symptom: in the light theme, with scroll bars that take up space (macOS "always", a mouse attached, Windows, Linux), the dark terminal of `#/terminal/<g>/<member>` ends in a light strip 15 px wide. Seen in Chromium in the demo; in the dark theme the strip is only a little lighter than the terminal.
- Cause: xterm's `.xterm-viewport` has `overflow-y: scroll` and inherits the page's `color-scheme`, so its scroll bar is drawn light. In xterm 6 that element is empty and never scrolls: the terminal scrolls by itself and draws its own bar, so the native one is a dead strip.
- Status: resolved on `fix/web-small-open-entries`: `.xterm-viewport` has `overflow-y: hidden` (`web/src/routes/Terminal.svelte`), and xterm's own bar shows, scrolls and can be dragged as before. That bar has a z-index of 11 and was drawn over a notification; `.term` now isolates it.
