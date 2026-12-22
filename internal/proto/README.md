# Protocol wire types

These structs describe the JSON exchanged during signalling, pairing, device-log
transfer, session setup, group reads, commands, the inbox of a host and the host
surface of a node ([`host.go`](host.go): `host.info`, `host.permit`, `pty.resize`, the
`groups` push and the host commands of `settings.set`, `agent.set`, `perm.set` and
the takeover). They do
not authenticate peers, apply rows or execute commands. The source of truth is
[the wire contracts](../../planning/contracts/).

An envelope's `p` is a **string**: its original UTF-8 bytes are signed. A batch
can mix row types, so its elements stay as JSON until the consumer reads `r`
(and `gone` for a deletion). Message bodies depend on `kind`. For a known
shape, e.g. an answered call, use `MessageRow[CallBody, CallAnsweredState]`;
a card's state is never `null`. A message that is not a card has the state
`NoCard`, which is `null` and nothing else. The body is fixed at creation; only
the card state changes, and two things the home writes: `opinion` and `settled` on a
`DecisionBody` when the secretary answers the card, and `Fix` on the row of a
correction. It rewrites nothing that was signed.

Live work ([`live.go`](live.go); [live.md](../../planning/contracts/live.md)) is no
row. A `LiveStep` is one flat struct for every kind of step: `Kind` says which of its
optional fields it has, and a kind the reader does not know is still read, so that one
new step does not cost a whole frame. `OK`, `Add`, `Del` and `Edits` are pointers
because `false` and `0` are values there. `LivePut` is answered with a plain success,
`LiveWatch` with `LiveWatching`, and `LiveRead`, a page or with `N` one step, with
`LiveSteps`; `Live` is the push. The body of a `text` is a `TextBody`, `{}` unless the
message corrects an AI, and `Fix` on its row says how far the AI is.

## Commands and items

Step 2 adds `watch.start` (plain success, as in `cmd-ok`), host command
`watch.end`, and item `watch` (always `msg`, never `task`). The required
`agents[].groups[].watchers` user-id list is `[]` without grants.
`watch:<g>:<member>` carries ordered, reliable, binary terminal bytes from
the node only; channel labels have no shared code definitions here.

There is one kind of group (P-8, decision of 2026-11-26): the group row,
`group create` and `group set` carry no kind, repository, branch, forge,
templates or check commands. An AI member carries `workspace`, the absolute
path of its folder on its host, in its row, `member add_ai`, `host.join` and
`agents[].groups[]` of `host.info`. `MemberAddPerson` (`member add_person`)
adds a person the home knows without an invitation; it has `user` and `name`
and no `id`, which is `n`. `HostWorkspacesRequest` and `HostWorkspaces` are
`host.workspaces` and its answer, which has no `t`. `hello` and `welcome`
carry `v` 6.

The task row has `report` (the submitted report message) and optional
`branch` and `commit`, with no slug, pull request, checks or line counts.
A submission is a `post` of kind `report`, and a host sends no task command
but `fail` and `preempted`. The body of `handback` is `EmptyBody`: its text
is the account. A manual
pause's `TaskWait` and the `reassigned` state of an approval card
(`ReassignedState`) carry `by`, the member who did it. So does the `system`
message of a hand-over, `ReassignedBody`, with `from` and `to`, the AIs.

Moved errors carry the destination device in `err.home`; codes remain text.

The payload of a command is read in two steps. The receiver reads `t`, and the
`op`, `kind` or `action` beside it, and then decodes the payload into the type
of that command ([`command.go`](command.go)): `GroupCreate`, `TaskStart`,
`Post[BriefBody]`, `Act`. The types hold `t` and those keys as text and do not
judge them; the home's command table does. Every home command starts with
`HomeCommand` (`g` is always there, `as` when a node signs for an AI), every
host command with `HostCommand` (`to` is always there).

- A `set` command carries only what it changes, so each of its fields is a
  pointer: nil is "not sent", and a pointer to `""` or to an empty list is a value.
- An optional text or id is a plain field with `omitempty`, left out when it is
  empty. An empty text that is sent all the same is read as left out. An empty
  id that is sent is refused, like any text that is no id: `"assignee":""`,
  `"as":""`.
- "At least one" is not judged here: a `set` that changes nothing decodes, and
  the home refuses it ([issues](../../issues.md)).
- `Post[B]` holds what the author signs of the body: the row's body type,
  `EmptyBody` for a summary, `ConfirmSigned` for a watch confirmation card.
  The home adds the rest.
- `MemberStatus[E]` carries a host's fact as one of the event types, which are
  the system bodies without `ai`. Read it as `MemberStatus[SystemCode]` first to
  learn the code.
- An `InboxItem` holds a plain `Item` object (`Item`), with no envelope or
  `cause`. `Msg` beside it stays as JSON, like a row in a batch; `Task` is a
  `TaskRow`.
- `NewNonce` makes a random 16-byte `ID` in canonical base64url spelling
  ([envelope.md, section 1](../../planning/contracts/envelope.md)).

Sender tests pass what their code encoded to `UnexpectedNulls`, with the JSON
Pointers that may be null for that shape (e.g. `/thread`, `/re` and `/state` for
a text message). It returns every other null, in lists as well.

The examples in [testdata](testdata/) are shared with the web client.
`go test ./internal/proto` checks encoding and decoding against them.
Use `go test ./internal/proto -update` only for an agreed change to the wire.

## One answer in Go and in the browser

Every example has one type here and one schema in the web client: the file map
`shapes` in [`shapes_test.go`](shapes_test.go), and `schemaOf` in
`web/src/lib/mock.ts`. Each test suite fails on an example it has no entry for.

[`testdata/wire.json`](testdata/wire.json) holds what the two readers must agree
on, and both suites read it. `-update` writes it from the tags of the types, after
the examples, so a changed tag shows as a changed line of that file:

- `shapes`: for the members each example has, which may be left out, which may
  be `null`, which numbers may be a fraction, which texts are random ids, and
  which members the frame's type keeps as JSON. Both suites change every value
  of every example in turn (left out, `null`, a list for an object and the
  reverse, a text for a number and the reverse, a fraction, 2^53, a text that is
  no id) and expect what these lists say.
- `cases`: examples with one value replaced, and whether they are read: which
  booleans may be `false`, and a kind of step that nobody knows.

Two things are outside this agreement. A member kept as JSON here (`opaque`) is
judged by whoever decodes it. And the web client's schemas name `t`, `op`, a
post's `kind` and an event's `code`, which the types here leave to their reader.

## Reading the wire

`Decode(data, &v)` is how a node reads everything that comes from the wire
([conventions, section 2](../../planning/contracts/conventions.md)); `encoding/json`
alone reads four things differently from a browser. An error from `Decode` is
`bad_request`.

- **Exact names.** A member whose name holds an upper-case letter, a long s or a
  Kelvin sign is dropped at every depth before decoding, so `TO` is never read as `to`.
- **Presence.** A field without `omitempty` must be there. `0`, `false`, `""` and `[]`
  are values.
- **`null`.** Only a pointer field without `omitempty`, a field its contract marks
  "or `null`", takes it. Anywhere else, an optional field included, it is refused.
- **Integers.** A number is read as its nearest double, and an integer field takes it
  only if that is a whole number of at most 2^53 - 1 either way: `2.0` is 2. A number
  beyond the largest double, which a browser reads as `Infinity`, is refused only by a
  field that reads it; elsewhere it is ignored like any member the receiver does not know.
- **Ids.** A field of type `ID` takes a random id, the canonical base64url spelling of 16 bytes
  (22 characters), and no other text, an empty one included. `n` and `g` of `PayloadHeader` have
  this type, and so has every id in a command payload, in an `Item`, and `g` of `inbox` and `ack`.
  Of the bodies a `post` carries, a confirm card's id is checked:
  `ai` of `ConfirmSigned`.
  The host and rendezvous surfaces use it too: `n` of `HostCommand` and `Beacon`, `g` of `Home`,
  `PTYResize`, `WatchStart`, `WatchEnd`, `HostJoin`, `HostLeave`, `HomeAdd`, `PermSet`,
  `Takeover` and `Reminder`, `ai` of `PTYResize`, every id of the live frames and of a `LiveStep`, `member` of `WatchStart`,
  `WatchEnd`, `HostLeave` and `Takeover`, `task` of `TakeoverStart`, and `g`, `member` and
  `task` of `AgentGroup`.
  Rows, the other message bodies and the frames that read
  a group still hold ids as plain strings ([issues](../../issues.md)).

A `json.RawMessage` is not looked into; decode it with `Decode` when its type is
known. So a wire type states the contract in its tags: `omitempty` for an optional
field, a pointer without it for "or `null`". Because `Decode` drops members by the
characters of their names, a wire type has no map whose keys are not fixed names:
such a key could hold an upper-case letter and would be dropped. `go test ./internal/proto` reads every
example in `testdata` with `Decode`. A missing field and a wrong type are told apart
only by the error text, which is for logs.

`testdata/crypto.json` is not a wire example: it holds the key, signature, pairing
and device-log test vectors of [`internal/identity`](../identity/README.md), which
writes and checks it. Nor is `testdata/wire.json`, described above. Nor is
`testdata/tools.json`: it is the MCP `tools/list` result of each kind of session
([mcp-tools.md, section 5](../../planning/contracts/mcp-tools.md)), between a CLI
and the node, where names follow MCP (`inputSchema`). Its type is `ToolLists`
([`tools.go`](tools.go)); the tests read it with `encoding/json`, refusing a member
the type does not name, not with `Decode`.

- `host.info` is answered with `HostInfo` and pushed as `HostInfoPush`, the same
  `HostState` without `re` and `ok`. `update`, `relay` and an agent's `account` may be `null`;
  each agent entry carries `Driver` (`Accounts`, `Takeover`) (`step-3/drivers.md` section 6).
- External AIs add the optional `tool` to AI member rows, `member add_ai`,
  `member set` and `host.join`, which also takes `account` for an external AI.
  Both `host.info` frames carry `exe` and an `external` agent entry. The
  `external` MCP tool list adds `next_item`, `done` and `report_usage`.
  `Handout` is the result of `wait` or a successful `next_item` that found work.
- People and confirmations (`step-2/people.md`, `step-2/confirm.md`) add `Invite`
  (`HomeCommand`, answered with `link` and `expires` in `CmdResult`), `Join`, `Role` on
  `MemberSet`, `MemberJoinedBody` and `MemberRemovedBody`, `HomeAdd` (`home.add`,
  populating `host.info.homes` with `home`), `ConfirmBody` and `ConfirmSigned` with
  card states (`pending`, `confirmed`, `denied`, `expired`), `call` state `denied`
  (`TimedState`), `"confirm"` in `PushOn.On`, `Reminder.Kind` and `TaskWait.Kind`, and `Asked` on
  `TaskRow`.
- Invitation codes (`step-2/people.md` 2.6) add `Code` (`HomeCommand` with `op` and `hours`, a
  pointer so that 0 is told from left out; `new` and `show` are answered with `code` and
  `expires` in `CmdResult`), `join` on `Welcome`, `hosts` on `ICEConfig`, and the host's `join`,
  which is a `RoomData`; `leave` is a `RoomID`.
- The rendezvous answer that names its server ([rendezvous](../../planning/contracts/rendezvous.md)
  2.1) adds `named` on `Challenge`.
- Accounts ([account.md](../../planning/contracts/account.md); [`account.go`](account.go)) add `acct`
  and `pty` on `ICEConfig`; the rendezvous frames `AcctHello` (`acct`), `LoginAsk` (`login`) and
  `LoginDone` (`login.done`, whose `ok` may be `false`), the `devlog` frame there being `Devlog`;
  the signed payloads `AcctMe`, `AcctBind`, `AcctLogin` and `AcctDeny`, which start with
  `AcctPayload` (`t`, `n`, `ts`; no `g`, no `to`) and travel in an `AcctRequest`; and the answers
  `Providers`, `AcctState`, `AcctLoginAnswer`, `AcctPerson` and `AcctError`. They are bodies of HTTP
  requests, not `ctl` frames: they have no `re` and no `ok`. `AcctIdentity` has no JSON form: it is
  what the account service hands its store.
- Invitations by person (`step-2/people.md` 2.7) add `InvitePerson`, `InviteOff` and `InviteCommand`
  (an `invite` with `op`; `Invite`, without one, still asks for a link), `invites` (`PersonInvite`)
  on `CmdResult`, a pointer so that the answer to `list` holds `[]` when there is none, and the
  signalling payload `Invited`. A person's account in a group (`step-2/people.md` 2.8) adds
  `MemberAcct` as `acct` on `HumanMemberRow` and on `MemberSet`.
- The secretary's choices (rc.16; [messages.md](../../planning/contracts/messages.md) 2.1, 2.4, 2.5
  and 3.3, [profiles.md](../../planning/contracts/step-3/profiles.md) sections 9 and 10) add, all
  optional: `recommend` and `reason` on `MeetingBody` and `MeetingSigned`; `model`, `effort`
  and `why` on `BriefTask` and `TaskAdd`, `model` and `effort` on `TaskRow`, and `lookup` (`BriefLookup`)
  on `BriefBody`; `opinion` and `settled` (`True`) on `DecisionBody`; `secretary_effort` on `GroupRow`
  and, as a pointer, on `GroupSet`; `offers` (`ModelOffer`) on `AIMemberRow` and, as a pointer so that
  `[]` is told from left out, on `MemberStatus`. `AddedSummaryBody` is the third body of a summary,
  which the home writes. `TaskChoice` is an entry of the `arg` of a brief's `confirm`: that `arg` is
  JSON text, which its reader decodes with `Decode` into `[]TaskChoice`. A decision card that waits
  for the secretary has the state `{"status":"asked"}`, a `StatusOnly`; its task waits with the kind
  `secretary`. The secretary's `settle` and `refer` are an `Act` with `as`; `refer` has no `arg`. `hello` and `welcome`
  carry `v` 6 (`group delete` adds `op: "delete"` on `GroupCommand`, `deleted` on `Welcome` and
  `Groups`, and error code `deleted`). The simpler task flow (`messages.md` 2.1, `board.md` 4.2,
  `mcp-tools.md` section 2) adds optional `reason` on `BriefBody`, optional `start` (`True`) on
  `MeetingBody` and `MeetingSigned`, and makes `MeetingStartedState.Act` and `MeetingEndedState.Act`
  optional (`*Envelope`, omitted when started directly by the secretary, covered by
  `row-msg-meeting-started-self` and `row-msg-meeting-ended-self`); `testdata/tools.json` requires `reason` on
  `propose_brief`, makes `recommend`/`reason` optional alongside `start` on `offer_meeting`, and
  removes `keep` from `archive_requirement`. `testdata/tools.json` stays synchronized with the host's
  live tool schemas (`TestToolListsMatchGoldenSchemas`, [mcp-tools.md](../../planning/contracts/mcp-tools.md), section 7).
- Presets and knowledge-base documents (`step-3/knowledge.md`) add optional `type`
  (the field `NoteType`, JSON `type`) and `name` on `NoteRow` and `Note` (answered with `id` and `replaced`
  in `CmdResult`), `preset` on `BriefBody`, and `q` on `FetchKind`. The tool lists in
  `testdata/tools.json` add `kb_put` and `kb_search` to every kind of session. Since P-8 the
  file has one task list, `task`, and `handback` in the `post` of every list but `external`.
- Member profiles (`step-3/profiles.md`) add `Profile` (`model`, `effort`,
  `tier`, `skills`) to AI member rows and `ProfileSet` to `member add_ai`, `member set` and
  `host.join`, `member` on `HostLeave`, `refresh` on `HostInfoRequest`, and `models` (`Model`) on each
  agent of `host.info`. AI defaults (`step-3/profiles.md`
  section 1a) add `follow` (`True`) to `AIMemberRow`, `MemberAddAI`, `MemberSet` and `HostJoin`,
  `defaults` (`*Profile`) on each agent of `host.info`, `AgentDefaults` (`agent.defaults`), and
  `ValidProfile` in [`profile.go`](profile.go).
- `AgentRecheck` (`agent.recheck`) is the host command of an owner who has signed a CLI in again
  ([commands.md, section 2](../../planning/contracts/commands.md)). It has no wire example yet:
  the example comes with the web's schema.
- `HostPermit` (`host.permit`, answered with `CmdResult` / `Success`) and
  `Permissions` (`permissions` on `HostState`, present only for a node running
  from its macOS app) carry macOS permission state and requests
  ([datachannel.md, section 7](../../planning/contracts/datachannel.md);
  [local.md, section 11](../../planning/contracts/local.md)).
- `True` is a boolean that decodes only `true`: `ok` of a success (`Success`), `off` of a push
  and `jump` of an item.
- In `SettingsSet`, `caps` is `AgentCaps`: a member per agent being changed, its
  caps whole. A field per agent, not a map, so that every name on the wire is fixed.
- `pair.browser`, `host.offline` and `host.online` are a `HostCommand` alone;
  `takeover.end` is a `Takeover`, `takeover.start` a `TakeoverStart`.
- `Beacon` is the payload of the signed local-network beacon; it has no `g` or `to`.
- `testdata/trace-local.json` holds the complete signed transcript of one
  confirmed task from request to summary
  ([trace-task.md](../../planning/flows/trace-task.md)). Its type is `TaskTrace`
  ([`trace.go`](trace.go)). The home writes it, not this package:
  `internal/home/trace_test.go` sends its signed commands through the home's
  command table and fails when the file differs from what the home answers, pushes
  and delivers; `go test ./internal/home -run TestTaskTraces -update` writes it
  again. `web/src/lib/trace.test.ts` verifies it on its own: the device log,
  every command signature, the rows, and the inbox items with their acknowledgements.
