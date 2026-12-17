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

A third observation ties a prompt to a run. On 2026-12-17 an agent ran `pnpm exec vitest run --config e2e/config.ts --project webkit e2e/guide.spec.ts` at about 14:28:43; a `SecurityAgent` process started at 14:28:47 and stayed open. Every `page.goto` of the web client in that run and in a later WebKit run timed out after 30 s, while a WebKit page that only showed text loaded in 23 ms. Chromium and Firefox runs of the same tests just before passed.

## Guidance

Run browser tests (Playwright vector and end-to-end suites) in CI — [`.github/workflows/e2e.yml`](../../../.github/workflows/e2e.yml), [`.github/workflows/browser-vectors.yml`](../../../.github/workflows/browser-vectors.yml), and [`.github/workflows/apple-webkit.yml`](../../../.github/workflows/apple-webkit.yml) — not on the macOS machine an agent drives.

## Why this matters

While a macOS `SecurityAgent` password prompt is open, macOS secure input blocks every synthetic keystroke, so an agent driving the screen cannot type anywhere (observed on 2026-12-03 from 03:32 to about 09:15).

## When to apply

- Whenever verifying browser tests (Playwright vector or end-to-end suites) while working on a macOS machine driven by an agent.
- Whenever an agent driving a macOS screen cannot type anywhere because a `SecurityAgent` password prompt is open.

## Examples

Do not run Playwright browser suites locally on an agent-driven macOS host; let the GitHub Actions browser workflows run on the pull request and on `main`:

- `.github/workflows/e2e.yml`
- `.github/workflows/browser-vectors.yml`
- `.github/workflows/apple-webkit.yml`

## Related

- [Linux-gated pull requests and uncurtailed rebuild runs](../../decisions/implemented/process/2026-12-03-linux-gated-pull-requests-and-uncurtailed-rebuild.md): defines where Linux browser jobs and macOS `Apple WebKit` jobs run in CI.

## Evidence

- **Source:** Direct operational observations on the macOS host on 2026-12-02 and 2026-12-03.
- **Check:** Observed a local Playwright WebKit run opening a Keychain password prompt on 2026-12-02, and observed the blocked-input window on 2026-12-03 from 03:32 to about 09:15 while a `SecurityAgent` password prompt held macOS secure input.
- **Observed outcome:** While the `SecurityAgent` prompt was open, macOS secure input blocked every synthetic keystroke and prevented the screen-driving agent from typing anywhere from 03:32 to about 09:15 on 2026-12-03.
- **Limits:** The link between the 2026-12-03 03:32 `SecurityAgent` prompt and any specific local browser run was not proven and is not claimed here. The 2026-12-17 link rests on timing (a prompt 4 s after a WebKit run started, page loads of the web client that never finished) and was not traced inside WebKit.
