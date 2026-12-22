# Agent Note: A live "watch it work" view of an AI

Status: rejected — the process already on the board task card is enough

## Problem

A person who wants to see what an AI is doing has the task's card, with the process of the task,
and the AI's terminal. On the public service the terminal opens over a direct connection only.

## Proposal

A live "watch it work" view in which the person follows an AI's work as it happens.

## Alternatives considered

- A read-only event stream of the AI's work that could also be watched over the relay. It would
  have required changing R-132 (the relay carries small data only, and the terminal is
  direct-only).
- Making the board card look like a live terminal.

## Why rejected

The process already on the board task card (its topics: progress, report, arrangement) satisfies
the owner; it does not need to look identical to the terminal. The only change is that a finished
card can still be expanded, so its process stays visible.

## Related

- Reversed by the owner on 2026-12-22:
  [Live work](../../implemented/feature/2026-12-22-live-work.md).
