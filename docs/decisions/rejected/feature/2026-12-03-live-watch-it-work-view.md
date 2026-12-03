# Agent Note: A live "watch it work" view of an AI

Status: rejected — the owner decided on 2026-12-03 that the process already on the task card is enough

## Problem

A person who wants to see what an AI is doing has the task's card, with the process of the task,
and the AI's terminal. On the public service the terminal opens over a direct connection only.

## Proposal

A live "watch it work" view in which the person follows an AI's work as it happens.

## Alternatives considered

The options not chosen:

- **A read-only event stream** of the AI's work.
- **Watching over the relay**, for a computer the browser reaches only through the relay.

## Why rejected

The owner decided on 2026-12-03 that the existing process on the task card is enough. Instead:

- A finished task's card on the board can be expanded again and shows its whole thread (PR #552).
- A "View current task status" button beside "Open terminal" on an AI's card jumps to the card of
  the task the AI is working on now (PR #555).
- The terminal itself stays direct-connection only on the public service.
