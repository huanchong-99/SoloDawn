---
title: "Local Playwright WebKit runs on macOS open Keychain prompts whose secure input blocks screen-driving agents"
date: "2026-12-03"
category: "workflow-issues"
module: "web/e2e"
problem_type: workflow_issue
component: "testing_framework"
severity: high
applies_when:
  - "Running Playwright browser tests when working on macOS with a screen-driving agent"
  - "A screen-driving agent on macOS cannot send any synthetic keystrokes while a system password dialog is open"
tags:
  - "macos"
  - "webkit"
  - "playwright"
  - "keychain"
  - "secure-input"
  - "ci"
---

# Local Playwright WebKit runs on macOS open Keychain prompts whose secure input blocks screen-driving agents

## Context

Two operational facts were observed on the macOS machine driven by agents:

- On 2026-12-02, a local Playwright WebKit run opened a macOS Keychain password prompt.
- On 2026-12-03, from 03:32 to about 09:15, a macOS `SecurityAgent` password prompt remained open; while a `SecurityAgent` password prompt is open, macOS secure input blocks every synthetic keystroke across the desktop session, so an agent driving the screen cannot type anywhere.

The causal link between the 2026-12-03 03:32 `SecurityAgent` prompt and a specific browser run was not proven; this lesson does not claim that a specific run caused the 03:32 prompt.

## Guidance

Run browser tests (Playwright vector and end-to-end suites) in CI — [`.github/workflows/e2e.yml`](../../../.github/workflows/e2e.yml), [`.github/workflows/browser-vectors.yml`](../../../.github/workflows/browser-vectors.yml), and [`.github/workflows/apple-webkit.yml`](../../../.github/workflows/apple-webkit.yml) — rather than locally on a macOS machine that an agent drives. Keep only non-browser checks (`go test`, `pnpm check`, and unit tests) local.

## Why this matters

When macOS secure input is held by an unattended `SecurityAgent` password prompt, every synthetic keystroke from an agent driving the screen is silently dropped until a human dismisses or authenticates the dialog, halting desktop-driven work for hours.

## When to apply

- Whenever verifying browser-level changes (`web/e2e/`, browser crypto vectors, or Playwright WebKit behaviour) on a macOS host driven by an agent.
- Whenever a screen-driving agent on macOS loses all keyboard input while mouse actions or shell commands still run (check for an open `SecurityAgent` password dialog).

## Examples

Run non-browser checks locally and delegate browser execution to CI on the pull request:

```sh
# Local (non-browser):
go test ./...
pnpm --dir web check
pnpm --dir web test

# Browser suites (run in GitHub Actions on the pull request and on rebuild, not locally):
# .github/workflows/e2e.yml, .github/workflows/browser-vectors.yml, .github/workflows/apple-webkit.yml
```

## Related

- [Linux-gated pull requests and uncurtailed rebuild runs](../../decisions/implemented/process/2026-12-03-linux-gated-pull-requests-and-uncurtailed-rebuild.md): defines where Linux browser jobs and macOS `Apple WebKit` jobs run in CI.

## Evidence

- **Source:** Direct operational observations on the macOS host on 2026-12-02 and 2026-12-03.
- **Check:** Observed a local Playwright WebKit run opening a Keychain password prompt on 2026-12-02, and observed the blocked-input window on 2026-12-03 from 03:32 to about 09:15 while a `SecurityAgent` password prompt held macOS secure input.
- **Observed outcome:** While the `SecurityAgent` prompt was open, macOS secure input blocked every synthetic keystroke and prevented the screen-driving agent from typing anywhere until the prompt cleared.
- **Limits:** The link between the 2026-12-03 03:32 `SecurityAgent` prompt and any specific local browser run was not proven and is not claimed here.
