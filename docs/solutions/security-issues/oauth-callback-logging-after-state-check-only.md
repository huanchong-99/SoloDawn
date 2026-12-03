---
title: "Log OAuth callback failures only after the state check passes, with provider, step, and status code"
date: "2026-12-04"
category: "security-issues"
module: "internal/rendezvous"
problem_type: "security_issue"
component: "logging"
symptoms:
  - "Unauthenticated callers can flood server logs by sending forged requests to `/auth/<provider>/callback`"
  - "Silent callback failures leave operators blind to misconfigured provider credentials or upstream outages"
root_cause: "logging_before_auth_check"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "Implementing or reviewing OAuth callback error logging in `internal/rendezvous`"
tags:
  - "oauth"
  - "logging"
  - "log-flooding"
  - "state-check"
---

# Log OAuth callback failures only after the state check passes, with provider, step, and status code

## Problem

On `/auth/<provider>/callback`, logging every failure lets anyone on the internet flood the server's journal by requesting the callback URL with forged or missing `state` parameters. Conversely, logging no callback failures at all hides real provider errors (such as a bad `client_secret`, token exchange failure, or upstream 5xx) from the operator.

## Symptoms

- Logging before `state` verification exposes the journal to trivial unauthenticated log flooding.
- Suppressing all callback logs makes real provider misconfiguration or outages invisible.

## What did not work

- Logging nothing on any callback failure (PR #566 initially suppressed all callback failure logs to prevent log flooding).
- Logging raw error strings, authorization codes, or provider response bodies (which risks leaking tokens or codes).

## Solution

Split callback failure logging at the `state` check (`internal/rendezvous/oauth.go`, PR #568):

1. **Before or at the `state` check:** log nothing. Anyone can forge a request that fails `state`.
2. **After `state` passes:** log one line containing only:
   - the provider (`google` or `github`),
   - the step (`token exchange`, `profile read`, or `store write`), and
   - the HTTP status code returned by the provider (`0` when there was no HTTP response).
3. Never log the authorization `code`, any access token, or raw provider error text.

## Why this works

Passing the single-use `state` check proves the request corresponds to a real sign-in started by this server, bounding log volume to actual sign-in attempts while still giving the operator the provider, failing step, and status code needed to diagnose outages or misconfiguration.

## Prevention

- Never log unauthenticated failures on public callback endpoints before verifying the server-issued `state`.
- Hold callback log lines to exact expected output in unit tests, asserting that no `code` or token appears (`internal/rendezvous/login_test.go`).

## Related

- `internal/rendezvous/oauth.go`
- `internal/rendezvous/login_test.go`
- PR #566 and PR #568.

## Evidence

- **Source:** Independent review of PR #566 and the fix in PR #568.
- **Check:** Unit tests in `internal/rendezvous/login_test.go` hold the callback log to exact lines and assert no `code` or token is logged.
- **Observed outcome:** Pre-`state` failures log nothing; post-`state` failures log one line with provider, step, and status code.
- **Limits:** Applies to the OAuth callback handler in `internal/rendezvous`.
