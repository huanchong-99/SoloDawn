---
title: "A field removed from a tool schema still passes host-level steps but fails every scenario that goes through MCP"
date: "2026-12-11"
category: "test-failures"
module: "features"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "bad_request: validating \"arguments\": validating root: unexpected additional properties [\"reviewer\"]"
  - "timed out after 2m56s waiting for a push on ctl, after a scripted secretary's propose_brief"
  - "Host-level scenarios that send the same field keep passing"
root_cause: "logic_error"
resolution_type: test_fix
severity: medium
applies_when:
  - "A change removes a property from a tool in internal/proto/testdata/tools.json"
  - "Acceptance fixtures or fake CLI scripts call that tool with hand-written arguments"
tags:
  - "acceptance"
  - "mcp"
  - "tool-schema"
  - "fake-cli"
---

# A field removed from a tool schema still passes host-level steps but fails every scenario that goes through MCP

## Problem

PR 606 removed the built-in review, and with it `reviewer`, `accept`, `fixes`, `check` and `foundation` from the schemas of `propose_brief`, `add_task` and `set_task`. The host and the home were changed and their unit tests passed. In CI, about 40 acceptance scenarios failed: s2_confirm (A9.x), s2_export (A9.27, A9.49), m9 (A12.63, A12.64), m5 (A5.5) and a10 external (A10.21, A10.22). Many of them ran into a 180 s wait, so the shard came close to its 30 minute limit, and its deadline cleanup then removed the temporary folders of the scenarios that still ran (`lstat /tmp/sds…: no such file or directory`, `unable to open database file: out of memory (14)`).

## Symptoms

- A scripted secretary's `propose_brief` or `set_task` answered `bad_request: … unexpected additional properties ["reviewer"]`, and the scenario then waited for a brief or a task row that never came.
- `features/host_tools_sec.feature` sent the same `reviewer`, `accept`, `fixes` and `check` and passed.

## What did not work

- Reading the failing scenarios one by one: the first lines of the log are the knock-on errors (out of memory, missing folders), not the cause. The cause is in the step error of the first scenario that timed out.

## Solution

Remove the fields from every fixture that calls the tools: the Go maps of the scripted CLIs in `features/*_test.go`, the JSON scripts in `internal/host/fakecli/testdata/`, and the JSON in feature files. Remove the step definitions and scenarios of the removed behaviour, and change the expectations that followed from it (here: no review step, the stage `ready` with the notice `req_ready`, one task fewer).

## Why this works

Two paths call a tool. A real or fake CLI calls it over MCP, and the MCP server validates the arguments against the schema in `tools.json`, which allows no additional properties. Host-level steps such as `callSecTool` (`features/host_tools_sec_test.go`) call `host.ToolsFor(caller)[name].Call` directly; the handler decodes into a Go struct, which ignores unknown fields. So a field that the schema no longer has is refused on the first path and silently ignored on the second.

## Prevention

- When a property leaves `tools.json`, grep the whole repository for it in tool arguments: `features/`, `internal/host/fakecli/testdata/`, `web/e2e/`, and not only the code that reads it.
- A host-level step that passes is no evidence that a fixture's arguments are valid; only a scenario through MCP checks them.
- When an acceptance shard reports out of memory or missing temporary folders near its time limit, look first for the scenario that timed out: those errors come from the deadline cleanup (`armDeadlineCleanups`, `features/helpers_test.go`).
