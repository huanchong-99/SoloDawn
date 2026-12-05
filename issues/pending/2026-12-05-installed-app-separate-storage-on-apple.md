### 2026-12-05 · limitation · Installed app uses separate storage from Safari on macOS and iOS

- Symptom: installing SoloDawn via Safari for macOS (Add to Dock) or on iOS (Add to Home Screen) starts the installed app as a new, unpaired browser instead of reusing Safari's paired identity, and opening a `#pair=` "add a browser" link opens in Safari rather than in the app.
- Cause: Safari on macOS and iOS isolates site storage (IndexedDB and `localStorage`) for installed web apps from Safari's browser storage and opens `#pair=` links in Safari. Only account sign-in (with number confirmation), or pairing a computer that has no owner, brings the installed app in; whether sign-in returns into the installed app on iOS is not verified on a real device.
- Expected: recorded as a platform limitation; the Settings App card warns before installing on Safari and iOS (`web/src/lib/appinstall.svelte.ts`, `apartNote`).
- Status: open
