---
title: "Check sender limits before dropping foreign payloads"
date: "2026-12-04"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "Adding `name` (1-64) and `by` (1-40) length checks to `isInvited` silently dropped valid invitations"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Validating incoming wire payloads whose fields are produced by another component or user input"
tags:
  - "validation"
  - "contracts"
  - "invited"
  - "truncation"
  - "web"
---

# Check sender limits before dropping foreign payloads

## Problem

Adding `name` (1–64) and `by` (1–40) length checks to `isInvited` silently dropped real invitations:

- When the inviting admin has left the group, home sends `by: ""`.
- The web client allows group names up to 80 characters and home only requires non-empty names.
- Inviter names have no 40-character limit in home or `JoinForm.svelte`.

Because `rendezvous.md` §2.3 sets neither limit, rejecting those payloads violated the contract and broke valid invitations.

## Solution

- Before putting a length limit on a foreign payload, check the sender's real limits in both the backend (home/node) and the web client's own inputs.
- Where the contract sets no limit, accept the payload and truncate only for display at the UI/view-model boundary (e.g. `AccountService.invited`), never by dropping the payload on the wire.
- Keep a single `isInvited` shape validator shared by `rendezvous.ts` and `acct-wire.ts`.
