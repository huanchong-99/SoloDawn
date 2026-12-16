### 2026-12-16 · bug · The runner's Microsoft apt source made `playwright install-deps` fail

- Symptom: the run of `main` at 901b2e7fb (run 49799000320, job "Chrome 137 end-to-end") failed in the step "Install browser system dependencies": `apt-get update` failed on both attempts because `packages.microsoft.com` answered 403.
- Cause: the ubuntu-24.04 runner image brings an apt source for `packages.microsoft.com` (`/etc/apt/sources.list.d/microsoft-prod.*`), and `playwright install-deps` runs `apt-get update` over every source. We install nothing from it: the Edge job downloads its `.deb` with `curl` and unpacks it with `dpkg-deb -x` in a later step (`.github/workflows/e2e.yml`, `.github/workflows/browser-vectors.yml`).
- Status: resolved: both workflows remove `microsoft-prod.*` from `/etc/apt/sources.list.d/` before the install loop (`rm -f`, harmless when absent); the Ubuntu sources stay.
