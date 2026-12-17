---
title: "Fakes first on PATH do not keep tests from starting the CLIs a computer has installed"
date: "2026-12-17"
category: "test-failures"
module: "host"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "Sessions with the name of a test appear in the history of a CLI that the developer uses"
  - "A test passes on CI and acts differently on a computer where the CLI is installed"
root_cause: "test_isolation"
resolution_type: test_fix
severity: high
applies_when:
  - "A test starts a node or a driver, and the product looks for more programs than the test has fakes of"
  - "The product finds a program at a fixed place when it is not on PATH"
  - "Mutation tests run over code that chooses which program to start"
tags:
  - "test-isolation"
  - "path"
  - "mutation-testing"
  - "dsh"
---

# Fakes first on PATH do not keep tests from starting the CLIs a computer has installed

## Symptom

Eight sessions of a DSH test lay in the DSH home of the person whose computer had run the mutation tests. Every test had its fake first on `PATH`, and CI had never shown anything, because a runner has no CLI installed.

## Cause

Three ways lead past a fake on `PATH`:

1. A node looks for every CLI with a driver, and a test has fakes of one or two. The others come from the rest of `PATH`.
2. A test that empties `PATH` to show "not installed" sends the search on to the fixed place of the desktop app.
3. A mutation of the condition that chooses between the two takes the installed app although the fake is there. The mutant is killed, but the program has run.

## Solution

Take the installed programs away from the whole test binary, not from one test: `TestMain` sets the fixed place to a file that does not exist (`internal/host/mcp_test.go`) or leaves the node without CLIs to look for (`internal/node/cmd_test.go`). Where tests start the built binary, put a program that always fails behind the fakes for every other CLI (`fakePath` in `features/acceptance_test.go`): a node takes it for a CLI that is not there, and since it is on `PATH`, the fixed place is not tried. The browser end-to-end tests do the same with the same programs (`noCLIs` in `web/e2e/config.ts`, put on every node's `PATH` by `environment()` in `web/e2e/nodes.ts` and by each spec that sets a `PATH` of its own). Before that, a node there found the DSH app, and `web/e2e/guide.spec.ts` counted three AIs instead of two on a Mac with the app installed.

## Prevention

Measure it, since a passing test says nothing. Put a folder first on `PATH` with a program for every CLI that writes its arguments and its parent process to a file and fails. For a fixed place, compile with `go test -overlay`, which replaces the source file by a copy with another path. Then run the tests and read the file: it must be empty. Give the run an empty home for the CLI as well (`DSH_HOME`), so that a hole costs nothing.
