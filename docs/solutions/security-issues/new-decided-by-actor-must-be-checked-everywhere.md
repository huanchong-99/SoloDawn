---
title: "When a new actor can decide a card, grep the whole repository for every status == decided check"
date: "2026-12-04"
category: "security-issues"
module: "internal/home"
problem_type: security_issue
component: "service_layer"
symptoms:
  - "An AI used a decision card settled by the secretary to approve a board agreement or rewrite a person-approved entry"
  - "The board entry recorded ok.by as the secretary's AI member id instead of a person"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: high
applies_when:
  - "A new command or actor can transition an existing card kind to an existing terminal status (such as decided)"
  - "Other modules or contract chapters previously assumed that status implied a human actor"
tags:
  - "authorization"
  - "decision-card"
  - "board"
  - "secretary"
---

# When a new actor can decide a card, grep the whole repository for every status == decided check

## Problem

Before the secretary's `act settle` was added, only a person could transition a decision card to
`state.status == "decided"`. `bputCard` in `internal/home/cmd_board.go` relied on that invariant:
it checked `card.Kind == cardKindDecision && briefStatus(card) == cardStatusDecided` and copied
`card.State.By` straight into `ok.by` of a board agreement or decision.

Adding `cardSettle` introduced the first path where a `decided` decision card has an AI (the
secretary) in `state.by` and `body.settled == true`. Because the constraint lived in another
contract chapter (`planning/contracts/board.md` §5.1, point 8) and `cmd_board.go` was not listed
in the unit's file list, `bputCard` was missed on the first pass.

## Symptoms

Found in security review before shipping; without the fix, the following would happen:

- A working AI could post a decision card that the secretary settles, then pass that card to
  `board put` to approve a new agreement or overwrite an entry a person had approved.
- `ok.by` would become the secretary's AI member id, bypassing the rule that only a person approves
  board agreements and decisions.

## What did not work

- Reviewing only the files listed in the unit scope (`cmd_card.go`, `card_asked.go`, `machine.go`,
  etc.) and checking authority inside `cardSettle` alone. The bug was in a consumer of `decided`
  cards in another file.

## Solution

Check `body.settled` in `bputCard` (`internal/home/cmd_board.go`) and refuse settled cards with
the same `conflict` as pending or expired cards, covered by both a unit test in
`TestBputApprovesByItsWriterOrByADecidedCard` and an acceptance step in
`features/home_board.feature` (A12.11).

## Prevention

- Whenever a change lets a new kind of actor (an AI, the secretary, the home, a host) produce an
  existing status like `decided`, `confirmed` or `approved`, grep the entire repository for every
  consumer of that status, not only the files listed for the unit.
- Cross-check all contract chapters that reference the card status, even when they live outside
  the primary contract file for the unit.
