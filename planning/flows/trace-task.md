# Trace: one confirmed task on the wire

One task from request to done, message by message, with who signs what and
what the home does. It follows `contracts/task-machine.md` rows 1 and 5.

This file is documentation: payloads are abridged. The complete signed golden
transcript is `internal/proto/testdata/trace-local.json`; it is written again
without the review step by the code package that removes built-in review
(the owner's decision of 2026-12-10).
`internal/home/trace_test.go` produces it by sending its signed commands
through the home and fails when it differs from its output;
`web/src/lib/trace.test.ts` verifies it on its own. It pins the device
keys, owner device log, initial group and member rows, sequence and task
counters, every command envelope and `re`-paired response, the resulting
`rows` pushes, and all five inbox items with their host `ack`s. The second
transcript, `trace-remote.json`, went with the forge: there is one flow,
with or without a remote, because the platform runs no Git (the owner's
decision of 2026-11-26).

Cast: the owner's browser, device `OB`. Node A, device `HA`: home of group
`G`; hosts the secretary `mS` and the AI `mX`, each added with a folder on
that computer (`workspace` on its member row). Both devices are in the
owner's log. Payloads below are shown without `n` and `ts`, and
envelopes as `signed by`.

## The steps

| # | From → to | Signed by | Payload (abridged) | The home then |
| --- | --- | --- | --- | --- |
| 1 | browser → home, `cmd` | `OB` | `{"t":"post","g":"G","kind":"text","text":"Show the connection path…"}` (id `M1`) | stores `M1`; item 1 for `mS` |
| 2 | secretary → home, `cmd` | `HA`, `as: mS` | `{"t":"post","kind":"brief","body":{"title":"…","reason":"One small change in one module.","criteria":[…],"tasks":[{"title":"Node: report path changes","assignee":"mX"}],"requester":"<owner>"}}` (id `M2`) | opens the requirement REQ-1 and writes its id into the card's `req`; stores the card, pending |
| 3 | browser → home, `cmd` | `OB` | `{"t":"act","g":"G","msg":"M2","action":"confirm"}` (nonce `C1`) | card confirmed (`state.act` keeps step 3's envelope); task `t1` (T-12) of REQ-1 `active`, its folder being free; the `task` message, whose id is `t1`; receipt for (`OB`, `C1`); item 2 for `mX`; item 3 for `mS` |
| 4 | AI `mX` → home, `cmd` | `HA`, `as: mX` | `{"t":"post","kind":"progress","thread":"t1","text":"Plan: add the event…"}` | stores it |
| 5 | AI `mX` → home, `cmd` | `HA`, `as: mX` | `{"t":"post","kind":"report","thread":"t1","text":"Path events are sent on every switch. Ran the tests: 42 passed. Commit 9f2c1ab on branch t12-path-events.","body":{}}` (id `M3`) | `report` = `M3`; `failures` = 0; task `done`; `system` `task_done`; REQ-1 `ready`; items 4 and 5 for `mS` |
| 6 | secretary → home, `cmd` | `HA`, `as: mS` | `{"t":"post","kind":"summary","thread":"t1","text":"Path changes are reported…"}` | fills the figures; summary card |

No host command moves the task: there is no branch, no check and no merge
to report. What `mX` did in its folder between steps 3 and 5 is its own
CLI's work and is on no wire.

## The items

By the owner's decision of 2026-11-21 (no attack-and-defence code,
`contracts/datachannel.md` section 6), each inbox entry carries a plain
unsigned `item` object (`item`, `ai`, `why` and the fields of its `why`),
with no `env` wrapper and no `cause`, `g` or `to`, alongside copies of the
`msg` and `task` rows it names as of delivery:

- Item 1 (`mention` for `mS`, to `HA`): names `M1`, with a copy of `M1`.
- Item 2 (`assign` for `mX`, to `HA`): names task `t1` and its `task`
  message, whose id is also `t1`, with copies of both rows; the owner's
  signed confirmation lives on the confirmed brief row (`M2.state.act`).
- Item 3 (`confirmed` for `mS`, to `HA`): names `M2`, with a copy of the
  confirmed brief row.
- Item 4 (`notice` for `mS`, to `HA`): names `t1`, `code` `task_done` and
  the `task_done` `system` message, with copies of that message and `t1`.
- Item 5 (`notice` for `mS`, to `HA`): `code` `req_ready`, naming REQ-1 in
  `req`.

Exact wire JSON for all five items and their `ack` frames is in
`internal/proto/testdata/trace-local.json`.

## What the host checks before acting

| Item | The host checks | Then |
| --- | --- | --- |
| 2 | the frame comes from `HA`, the home of `G`; `mX` runs here; when taken, `t1` is active for `mX` | closes the task sessions of `G` whose task is final or has another assignee; checks that `mX`'s folder exists; creates the task session there |

The `task` and `msg` rows inside an item are what the turn is written from
(`contracts/drivers.md` section 3).

## Who may complete the task

At step 5 the home checks that `thread` is `t1`, that `as` is its assignee
and that the task is not final. A second report on the done task is
`conflict`.

The home checks nothing about a folder, a branch or a commit: it cannot.
What the report says about them is the assignee's statement
(`risks.md` K-30).

## Across two computers

With `mX` on a node B, device `HB`, the same commands travel, steps 4 and 5
signed by `HB`, and item 2 goes to `HB`. The platform moves no file between
the two (R-111).
