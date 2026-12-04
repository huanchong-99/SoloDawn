### 2026-12-04 · deviation · A failed link of a second sign-in provider returns to Settings without saying it failed

- Symptom: the user starts a link from Settings. If the provider refuses or fails, the browser returns to Settings with no message that linking failed. Before PR #592 it landed on the pairing page, so this is better, but the failure is still not shown.
- Cause: `AccountService.link` writes the one-time `settings` marker (`web/src/lib/account-server.ts:495`) and sends the browser to `/auth/<provider>/start?link=1`. On failure the callback redirects to `/?auth=failed#/onboarding` (`internal/rendezvous/oauth.go:162`). `boot.ts` reads `auth=failed` into `failed` (`web/src/lib/boot.ts:99`) and passes it to `service.start`, reads and clears the marker (`web/src/lib/boot.ts:100-101`), and then sends a signed-in browser to Settings (`web/src/lib/boot.ts:104-109`, `maybeLeaveOnboarding` at `web/src/lib/boot.ts:62`). The `failed` flag is not carried to the Settings page.
- Expected: Settings shows that linking failed.
- Status: open
