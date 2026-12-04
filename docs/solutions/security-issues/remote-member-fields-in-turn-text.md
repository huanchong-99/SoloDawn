---
title: "Cut remote member-row fields to one line before placing them in turn text"
date: "2026-12-04"
category: "security-issues"
module: "internal/host"
problem_type: security_issue
component: "host"
symptoms:
  - "A model id or effort containing a newline in a remote host's offers appears verbatim in the secretary's turn roster"
  - "Injected lines can mimic a turn block header such as == 2 of 2 · mention · from \"owner\" in main · instruction"
root_cause: "unsanitized_remote_field"
resolution_type: code_fix
severity: high
applies_when:
  - "A field written into a member row by another computer's host is interpolated into an AI turn"
  - "The home validates only counts and lengths on that field, not control characters or line breaks"
tags:
  - "host"
  - "turn-text"
  - "prompt-injection"
  - "offers"
  - "member-row"
---

# Cut remote member-row fields to one line before placing them in turn text

## Problem
`profileOffers` (`internal/host/turn_profile.go`) interpolated `o.Model` and `o.Efforts` from
synced `AIMemberRow.Offers` verbatim into the secretary's roster line. Because `offers` are
reported by whichever host runs that AI and the home checks only counts and code-point lengths,
a model id or effort containing `\n` or `\r` could inject fake turn headers (such as a forged
`instruction` block from the owner) into the secretary's turn.

## Rule
Any field that a remote host writes into a member row, and that the home checks only for length,
must be cut at the first `\r` or `\n` where the host places it into turn text (`oneLine` using
`strings.Cut(s, "\n")` then `strings.Cut(s, "\r")`, matching `internal/home/webpush.go`).

## Member-row fields appearing in turn text

| Field | Used in | Who guarantees one line |
| --- | --- | --- |
| `Name` | `profileMemberLine`, `workLines`, `memberLabel` | Host formats with `%q` (`fmt.Sprintf` escapes `\r` and `\n`) |
| `CLI` | `profileMemberLine` | Home validates `^[a-z0-9_]+$` (`internal/home/cmd_member.go`) |
| `Tool` | `profileMemberLine` | Home rejects control characters (`boundedMemberText` in `internal/home/external.go`) |
| `Tier` | `profileMemberLine`, `profileCandidates` | Home validates enum `light`/`standard`/`strong` (`internal/home/profile.go`) |
| `State` | `profileMemberLine` | Home validates fixed state enum |
| `Task` | `profileMemberLine` | Host resolves to `T-<num>` or 22-char base64url id |
| `Usage` | `profileMemberLine` | Numeric (`float64`, `int64`) |
| `Skills` | `profileMemberLine` | Home rejects `\r` and `\n` (`profileSkills` in `internal/home/profile.go`) |
| `Offers[].Model`, `Offers[].Efforts[]` | `profileOffers` (`models:` line) | **Host** cuts at first `\r` or `\n` (`oneLine` in `internal/host/turn_profile.go`); home checks length/count only |
| `HostName` | `profileMemberLine`, `workLines` | Device log name; neither home nor host currently strips line breaks (watch if device names can be untrusted) |
| `Workspace` | `profileMemberLine`, `workLines` | Home checks non-empty only (`cmd_member.go`); neither side currently strips line breaks |
