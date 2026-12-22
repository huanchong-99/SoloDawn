---
title: "A session id does not mean that the model has the prompt"
date: "2026-12-22"
category: "integration-issues"
module: "host"
problem_type: integration_issue
component: "session_runtime"
symptoms:
  - "An AI goes on with a task and does something else than its plan says"
  - "The first message in the CLI's own session file is \"Continue the task.\""
root_cause: "async_timing"
resolution_type: code_fix
severity: high
applies_when:
  - "Something is told to a CLI once and counted as known because the write worked or the CLI has a session"
  - "A turn can be interrupted right after its prompt was sent"
tags:
  - "dsh"
  - "interrupt"
  - "prompt"
  - "session"
---

# A session id does not mean that the model has the prompt

## Symptom

A task was interrupted at its very start and went on later. Its AI had never been told the plan. All the node had written was accepted without an error, and the CLI had a session id.

## Cause

A CLI takes a prompt, answers with a session and a turn, and only then asks its model. The real DSH writes the prompt into the conversation at that last step. A `session/cancel` 7 ms after the prompt came before it: the turn ended as cancelled, and the prompt was gone. The events in between (a session id, `Active`, usage) are sent by the CLI, not by the model.

## Solution

What a turn told counts as known when something came back for it that only the model can cause: words, an action, a tool call, a permission request, or a completed end. Until then the session keeps the text (`tell` and `heard`, `internal/host/told.go`), and its next turn tells it again, whole.

## Prevention

- Do not take a write that worked, a session id or a started turn for a delivery to the model. Ask what came back.
- When in doubt tell it again: a model that reads a text twice does no harm, one that never read it does.
- Do not wait before an interruption. The gap has no length to wait for, and it exists for a CLI that crashes as well.
- Let the fake forget as the real program does (`dshAsked` in `internal/host/fakecli/dsh.go`). A fake that answers each prompt at once hides this.
