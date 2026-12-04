# Agent Note: A self-hosted rendezvous may let the terminal pass its relay

Status: implemented

## Problem

The terminal of a takeover runs only on a direct connection: a node answers `relay` to
`takeover.start` on a relayed path, and the web client greys out "Open terminal" there (R-132;
[takeover](../../../../planning/flows/takeover.md)). The rule has no exception, and the grey button
says nothing about one.

The relay of the official service runs on the project's own server, whose traffic is limited. A
self-hoster runs a relay of their own and may want the terminal on it.

## Decision

The owner decided this on 2026-12-03, in the discussion that closed the rc.15 test. His words are
translated from the Chinese of the coordinator's decision log, which is not in the repository.

1. **The official service keeps the terminal on direct connections.** "Otherwise it all goes
   through my traffic, and my traffic is not enough; this was done right."
2. **A self-hosted service can turn the terminal over its relay on.** The public service does not
   support it; a deployment of one's own may.
3. **The greyed-out button gets a mark** whose hint reads: "If you use a self-hosted client, this
   option can be turned on."

How it is carried, chosen by the coordinator under the owner's delegation on 2026-12-04
([rendezvous](../../../../planning/contracts/rendezvous.md), sections 2.1, 3 and 6):

- `solodawn rendezvous --relay-terminal` makes the service say `"pty": true` in `ready` and in
  every answer to `ice`.
- A node accepts `takeover.start` on a relayed connection only when every rendezvous it uses said
  so. A node cannot tell whose relay carries a connection, so one service that does not say it
  keeps the terminal direct.
- The browser reads the same mark to offer the terminal on a relayed path.
- The official service is started without the flag.

Watching an AI's terminal without taking it over is not changed by this: it stays on direct
connections.

## Alternatives considered

**No terminal over any relay, as before.** That is R-132 as it stood. The owner's reason for the
rule is the official server's traffic (decision 1), which does not hold for a relay someone else
runs, so he opened it for self-hosted services (decision 2).

**The terminal over every relay, the official one included.** The owner rejected it: the official
relay's traffic would be spent on terminal streams (decision 1).

**A read-only view of the AI's work that also runs over the relay**, with a change to R-132 for it,
was discussed in the same session and dropped: the owner found the progress shown on a task's card
enough. It is not part of this record.

## Consequences

- A terminal stream is far more traffic than chat. The relay quota is per device and per day
  (`--relay-quota-mb`, 50 MB by default): an operator who sets the flag raises it, or the terminal
  stops when the quota is spent.
- A node that uses two services, one with the mark and one without, gets no terminal over a relay.
  That is the cautious reading of an ambiguous case, and the hint does not explain it.

## Verification

- Implemented across PR #561 (`planning/contracts/rendezvous.md` sections 2.1, 3, and 6), PR #563 (node `RelayTerminal` check and acceptance scenarios A7.5), PR #565 (`planning/flows/takeover.md` section H), PR #566 (`solodawn rendezvous --relay-terminal` flag and `pty: true` signalling field), PR #571 (web `relayTerminal.allowed` from `pty`), and PR #575 (`docs/cookbook/self-hosting.md` and `planning/risks.md` K-58).
- Without `--relay-terminal`, `ready` has no `pty`, on a relayed path "Open terminal" is disabled with the hint, and a relayed `takeover.start` is answered `relay` (A7.5, PR #563, PR #566, PR #571).
- With `--relay-terminal` on every rendezvous a node and browser use, `ready` and `ice` say `pty: true`, the button is offered on a relayed path, and takeover runs through the relay (A7.5, PR #563, PR #566, PR #571).
- On a direct path, terminal takeover behaves unchanged in both cases (A7.5, PR #563).
