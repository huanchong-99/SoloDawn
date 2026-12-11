---
title: "DSH ACP runs create ~/.dsh/profiles/acp and hang after sandboxed stream drops"
date: "2026-12-11"
category: "best-practices"
module: "host"
problem_type: "best_practice"
component: "dsh_driver"
severity: "medium"
applies_when:
  - "Running `dsh --profile acp` in probes, live tests, or sandboxed environments"
  - "Diagnosing a hung second `session/prompt` after a network-blocked first turn"
tags:
  - "dsh"
  - "acp"
  - "sandbox"
  - "streaming"
  - "side-effects"
---

# DSH ACP runs create ~/.dsh/profiles/acp and hang after sandboxed stream drops

## Context

When probing or running `dsh --profile acp` (verified on macOS with `@deepseek-ai/dsh@0.2.2-rc.5`), two non-obvious runtime behaviours occur:

1. Any `dsh --profile acp` invocation creates `~/.dsh/profiles/acp` (four small files) on disk, even if no prompt is sent.
2. When `dsh --profile acp` runs inside a sandboxed shell without outbound network access, a model turn fails with `turn failed: DeepSeek Messages stream ended before message_stop`, and the subsequent `session/prompt` on that same connection hangs instead of returning an error.

## Guidance

1. Do not assume `dsh --profile acp` is filesystem-read-only: redirect `session-persistence-jsonl.config.root` via `--patch` during model probes so `~/.dsh/sessions/` stays clean, and expect `~/.dsh/profiles/acp` to be created.
2. Never run live DSH model turns inside a network-blocked sandbox. The driver does not restart DSH on `stream ended before message_stop`; if a follow-up `session/prompt` hangs on that connection, the host's turn watchdog is what recovers by killing and recycling the process.

## Why this matters

Sending a follow-up `session/prompt` after a sandboxed stream drop stalls the driver until the caller's turn timeout kills the process, and unpatched model probes can leave empty session files behind in the user's DSH home directory.

## Evidence

- **Source:** Real-machine macOS probe of `@deepseek-ai/dsh@0.2.2-rc.5` (`dsh --profile acp`, 2026-12-11).
- **Observed outcome:** `~/.dsh/profiles/acp` was created with four small files; under a network-blocked sandbox, the first prompt returned `turn failed: DeepSeek Messages stream ended before message_stop` and the next prompt hung.
