---
title: "Browser-only feature files require @web, and absence assertions require a positive sync point"
date: "2026-12-04"
category: "test-failures"
module: "web/e2e"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "Go acceptance test shards fail with `step is undefined` on new browser-only `.feature` scenarios under `features/`"
  - "Browser e2e tests asserting that an ignored item stays hidden or a button stays disabled pass even when the underlying state has not settled"
root_cause: "missing_guard"
resolution_type: "test_fix"
severity: "high"
applies_when:
  - "Adding browser-only Playwright `.feature` files under `features/`"
  - "Writing browser e2e assertions that verify something does not appear or remains disabled"
tags:
  - "e2e"
  - "cucumber"
  - "web"
  - "acceptance"
  - "sync-point"
---

# Browser-only feature files require @web, and absence assertions require a positive sync point

## Problem

1. **Missing `@web` tag on browser-only feature files**: The Go acceptance runner (`features/acceptance_test.go`) excludes browser scenarios using the tag filter `~@web`. Any `.feature` file under `features/` without `@web` is picked up by the Go acceptance shards; because its browser steps have no Go step definitions, the shards fail with `step is undefined`.
2. **Vacuous absence assertions**: In asynchronous browser e2e tests, asserting immediately that an element is absent (e.g., an ignored invitation card after reload) or disabled (e.g., a terminal button that is also disabled while offline or before the peer path is known) can pass before the relevant event even arrives.

## Solution

- Browser-only feature files under `features/` are named `features/e2e_*.feature` and carry `@web`. Do not name them `features/web_*.feature`: `web/features/shell.spec.ts:485-492` requires every `features/web_<slice>.feature` (except `web_e2e.feature`) to be loaded by a matching Vitest slice spec `web/features/<slice>.spec.ts`.
- Naming browser e2e files `features/e2e_*.feature` also ensures the CI path filter counts the file as a Go change and runs `acceptance-race`, which proves that `@web` excludes the scenarios cleanly. Verify locally with `go vet -tags acceptance ./...`, a pinpoint acceptance run `go test -tags acceptance -run '^TestFeatures/<scenario name>$' ./features/`, and `cd web && pnpm exec vitest run features/shell.spec.ts`.
- Before asserting that something is absent, wait for a **positive sync point**—an event on the same channel that is guaranteed to arrive once the state is live (for example, sending a second invitation to another group after reload and waiting for that card to appear before asserting the ignored invitation did not return; or waiting for `.relay-hint` before asserting a relay-blocked button is disabled).
