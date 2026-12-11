### 2026-12-11 · unverified · DSH on Windows: desktop-app CLI path, Chinese UTF-8 stdio, and console window flash

- Symptom: On Windows, the DSH desktop app's embedded CLI location has not been verified, nor has `dsh --profile acp` been run on native Windows to confirm UTF-8 Chinese text arrives intact over stdio and `detachTerminal` prevents a console window flash.
- Cause: Step 0 and Step 1 ran on Linux VM and macOS only. `dshDriver.Binary()` currently checks `PATH` and the macOS app-bundle path (`/Applications/DeepSeek Harness.app/Contents/Resources/runtime/cli/bin/dsh`).
- Expected: Verify the Windows desktop-app CLI path (add fallback if installed outside `PATH`), confirm Chinese UTF-8 round-trips cleanly over stdio on Windows, and confirm no console window flashes when starting `dsh --profile acp`.
- Status: open
