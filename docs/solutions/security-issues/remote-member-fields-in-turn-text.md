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
Any single-line field that another computer's host or member can write (from a member row, host
event, task, board entry, or card body) and that the home does not restrict to one line must be
cut at the first `\r` or `\n` where the host places it into turn text (`oneLine` in
`internal/host/turn_profile.go`, using `strings.Cut(s, "\n")` then `strings.Cut(s, "\r")`,
matching `internal/home/webpush.go`). Cutting at the host also covers rows written by older or
foreign hosts.

## Remote fields appearing in turn text

| Field | Used in | Who guarantees one line |
| --- | --- | --- |
| `Member.Name` | `profileMemberLine`, `workLines`, `memberLabel`, `profileCandidates`, `taskStartLines` (`reviewerName`), `board_view.go` (`quoteBoard`), `turn_board.go` | **Host**: `%q` where quoted with `fmt.Sprintf`, `oneLine` in `taskStartLines` (`internal/host/turn.go`) and `quoteBoard` (`internal/host/board_view.go`) |
| `Member.CLI` | `profileMemberLine` | Home validates `^[a-z0-9_]+$` (`internal/home/cmd_member.go`) |
| `Member.Tool` | `profileMemberLine` | Home rejects control characters (`boundedMemberText` in `internal/home/external.go`) |
| `Member.Tier` | `profileMemberLine`, `profileCandidates` | Home validates enum `light`/`standard`/`strong` (`internal/home/profile.go`) |
| `Member.State` | `profileMemberLine` | **Host** cuts with `oneLine` (`internal/host/turn_profile.go`); home's `hevStatus` does not validate the enum |
| `Member.Task` | `profileMemberLine` | Host resolves to `T-<num>` or `proto.ID` (22-char base64url) |
| `Member.Usage` | `profileMemberLine` | Numeric (`float64`, `int64`) |
| `Member.Skills` | `profileMemberLine` | Home rejects `\r` and `\n` (`profileSkills` in `internal/home/profile.go`) |
| `Member.Offers[].Model`, `Efforts[]` | `profileOffers` (`models:` line) | **Host** cuts with `oneLine` (`internal/host/turn_profile.go`); home checks length/count only |
| `Member.HostName` | `profileMemberLine`, `workLines`, `workWhere` | **Host** cuts with `oneLine` (`internal/host/turn_profile.go`, `turn.go`, `turn_board.go`) |
| `Member.Workspace` / `Session.Folder` | `profileMemberLine`, `workLines`, `taskStartLines` | **Host** cuts with `oneLine` (`internal/host/turn_profile.go`, `turn.go`) |
| `Item.Detail` (`task fail`) | `noticeBody` | **Host** cuts with `oneLine` (`internal/host/turn.go`) |
| `Task.Title` / `Task.State` | `assignBody`, `taskStartLines`, `reviewLines`, `board_view.go` (`quoteBoard`, plain fallback) | **Host**: `%q` in `turn.go`, `oneLine` in `quoteBoard` and `mapTaskEntry` (`internal/host/board_view.go`) |
| `Task.Branch`, `Task.Commit` | `workWhere`, `appendDoneDetails` | Home rejects `\r`/`\n` in `Branch` and validates hex regex on `Commit` (`internal/home/cmd_review.go`) |
| `Group.Repo` | `boardLead`, `digest` | Home rejects `\r` and `\n` (`grpRepoFits` in `internal/home/cmd_group.go`) |
| `Req.Title` | `boardLead`, `digestLine`, `buildMeet`, `skippedMeeting`, `reqNotice` | Home rejects `\r`/`\n` (`cmd_req.go`, `cmd_meeting.go`) and host formats with `%q` |
| `Board.What` | `claimHead`, `boardClaimFree` | **Host** cuts with `oneLine` (`internal/host/turn_board.go`); home's `bputWhatFits` checks `\n` only |
| `Board.Text` (one-line summary) | `boardText` (`entryBody`, `releasedLines`) | **Host** replaces `\r\n`, `\r`, and `\n` with spaces (`boardTextNewlines` in `internal/host/turn_board.go`) |
| `Brief.Preset` | `appendTaskPreset`, `appendReviewPreset` | Home rejects control characters (`internal/home/preset.go`) |
| `Brief.Tasks[].Title` | `formatBriefMsg`, `briefPartLines` | **Host**: `%q` in `briefPartLines`, `oneLine` in `formatBriefMsg` (`internal/host/turn.go`) |
| `Decision.Recommended` | `askedLines` | **Host** cuts with `oneLine` (`internal/host/turn.go`) |
| `ReviewItem.File` | `formatReviewLoc` | **Host** cuts with `oneLine` (`internal/host/turn.go`) |
