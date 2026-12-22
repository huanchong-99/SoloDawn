# Contract: data-channel protocol

What travels on a WebRTC connection between a client and a node. Row
shapes are in `contracts/rows.md`, the commands in `contracts/commands.md`.
Two surfaces share the channel and its framing: the **home surface**, any
client talking to a group home, and the **host surface**, the owner's
browser talking to one of the owner's nodes. A node answers both; which
messages it accepts from a peer depends on who the peer is (section 8).

## 1. Channels

| Label | Created by | Type | Carries |
| --- | --- | --- | --- |
| `ctl` | the offering side, in the offer | ordered, reliable, text | everything in this file except terminal bytes |
| `pty:<g>:<member>` | the owner's browser, after `takeover.start` succeeded | ordered, reliable, binary | raw terminal bytes, both directions |

## 2. Framing on `ctl`

- One JSON object per message. Field `t` is the type.
- The rules for every frame are in `contracts/conventions.md`: presence
  (section 2); requests, answers and pushes (section 3); sizes (section 4).
- A result too large for one message is split (`rows` batches, `fetch` pages).
- A message that is not a JSON object, or whose `t` the receiver does not
  know, is answered `bad_request` when it carries a request `id`, and is
  dropped otherwise. The connection stays open. A browser serves no
  request, so it answers `bad_request` to every message with an `id`.
- A response that names no request still waiting is dropped. A response
  fails the request it names, on the receiving side, when it decodes
  neither as an error nor as the answer its section gives. Decoding is
  that of `contracts/conventions.md` section 2 ("At run time", "Only what
  is read is judged"), which ignores the members the answer does not
  read: `{"t":"synced","re":4,"ok":true,"g":"…","seq":7}` answers a `cmd`
  as `{"re":4,"ok":true}`. A request failed this way has had no response
  from the other side, and the connection stays open.
- Sending on `ctl` never waits: when more than 1,024 × 60 KiB (60 MiB) is
  already buffered on the data channel, or when a connection's outbound
  backlog exceeds 1,024 frames, the node closes that connection so the peer
  reconnects and syncs.

## 3. Session

The client's first message, `hello`, and the node's answer, `welcome`:

```json
{"t":"hello","id":1,"v":6,"kind":"browser","name":"phone browser","addrs":[]}
{"t":"welcome","re":1,"ok":true,"v":6,"device":"<node device id>",
 "name":"workstation","version":"v0.3.1","time":1763600000000,
 "addrs":["ws://192.0.2.10:47800/rv","wss://rv.example/rv"],
 "groups":[{"g":"Qm1…","name":"Website","seq":812}],"owner":true}
```

| Field | Meaning |
| --- | --- |
| `v` | protocol version: 6, the one version there is. A node answers `version` to a `hello` with any other `v`; 1 and 2 are what `v3.0.0-rc.1` spoke, 3 is the version before the group board, 4 the one before the secretary's choices and 5 the one before built-in review was removed (why each had to change: `contracts/board.md` 2.8). A client, a browser or a node that connects to a home, sends 6 and nothing else: answered `version`, it stops and says that the node and the client must be updated together. It never sends `hello` again with a lower `v`, and it takes no `welcome` whose `v` is not 6 |
| `kind` | `browser` or `host` |
| `addrs` | where the sender can be signalled. In `hello`, URLs at which this node may be reachable, `[]` from a browser. In `welcome`, what reaches the node without the rendezvous: its own `ws://<address>:<port>/rv` URLs, then its rendezvous URLs (`contracts/rendezvous.md` section 4) |
| `time` | the node's clock, in Unix milliseconds, when it sends `welcome` |
| `groups` | groups homed on this node that the peer's person may read |
| `deleted` | optional, omitted when empty: the ids of the groups that were deleted on this home and had this peer's person as a member (`contracts/commands.md` 1.1; `contracts/storage.md` section 2, `deleted`) |
| `owner` | true if the peer is a device of this node's owner; the host surface is then available |
| `join` | optional; the id of the group of the peer's invitation or code. There only in the `welcome` to a joining peer (`contracts/step-2/people.md` section 5) |

- When the list of groups for a connected peer changes, the node pushes
  the whole list again, entries as in `welcome`, `[]` when the peer may
  read no group here: `{"t":"groups","groups":[{"g":"Qm1…","name":"Website","seq":812}]}`.
  It carries `deleted` as `welcome` does. Absence from `groups` alone does
  not mean deletion: a group that moved looks the same. What a node and a
  browser do for a group named in `deleted` is in `contracts/commands.md`
  1.1.
- A node keeps one inbound connection per client device. On first application
  of a valid ordinary offer it closes that signer's previous inbound
  connection before it starts the new checks; a copy or a replay closes
  nothing (`contracts/rendezvous.md` 2.3; hello timeout: `flows/connect.md`
  step 15). Nothing is carried over: the client reads again with `sync`.
- A `hello` on a connection that has already had one is answered with a
  fresh `welcome`. A client sends it again when pairing has enrolled the
  newcomer, whichever side that is, and reads `owner: true` from the answer.
- Each side decides what its path is from the candidate pair its own stack
  selected. Nothing a peer says about the path is used for a rule.

### 3.1 Device logs

```json
{"t":"devlog","user":"<user id>","entries":[{"p":"…","k":"…","s":"…"}]}
```

A push, in either direction, with entries of one person's device log in
order (`contracts/envelope.md` section 4). The receiver applies each entry
by the log's own rules; who sent the frame does not matter, because every
entry carries its own signature. It is the only way log entries travel:

- during pairing (`flows/pairing.md`);
- after every `welcome`, each side sends every log the peer has a reason to
  know, in full from version 1;
- a device that accepts a new entry forwards it to every connected peer
  that keeps that log.

A log split over several `devlog` frames is adopted once it is complete.

## 4. Reading a group (home surface)

### `sync` (request)

```json
{"t":"sync","id":2,"g":"Qm1…","since":0,"state_only":false}
```

The home takes the group's current sequence number S together with a read
view of the database as it is at S, subscribes this connection to every
change after S, and then sends, in this order:

1. `{"t":"reset","g":"Qm1…"}`, only if the client must drop its cache
   (`flows/sync.md` C);
2. `rows` pushes with what the client is missing, read from that view, so
   that a write made while they are being sent neither hides nor changes
   any of them;
3. the response `{"t":"synced","re":2,"ok":true,"g":"Qm1…","seq":S}`;
4. from then on, every change after S, as `rows` pushes.

With `state_only: true`, steps 2 and 4 carry only the state rows: `group`,
`member`, `device`, `task` and `req` rows, and the `board` rows whose
requirement is not archived (`contracts/board.md` 2.6).

With `state_only: false`, what step 2 carries depends on `since`. From 0,
or after a `reset`: the state rows, the pending cards and the newest page
of the main line. A decision card that is `asked` is sent with the pending
ones: it is open, and a person may answer it (`contracts/messages.md`
3.3). From a cursor the home still serves: every row written
since. Step 4 carries every row of every change. So a full reader also
receives the `rev` rows of the board, in step 4 and in a read from a
cursor, and such a read can hold `board` rows of a requirement that was
archived since. A client accepts a `rev` row and need not keep it, and it
shows no entry of a requirement whose row it holds archived.

### `rows` (push)

```json
{"t":"rows","g":"Qm1…","rows":[ {"r":"task", "seq":813, …}, {"r":"msg", "seq":814, …} ]}
```

Rows are in increasing `seq`. A row is applied only if no row with the same
`r` and `id` is cached or its `seq` is higher than the cached one's; an
equal or lower `seq` changes nothing and does not move the cursor. A
`gone: true` row stays cached as a marker that is not shown, so that an
older copy arriving later (a `fetch` page) cannot bring the row back.

The client's cursor for a group, the `since` of its next `sync`, is 0 at the
start and again from every `reset`; it becomes S at the `synced` that
follows, and then the `seq` of each live row it applies. Rows received
before `synced` and rows from `fetch` never move it.

### `fetch` (request)

```json
{"t":"fetch","id":3,"g":"Qm1…","thread":"<task id>","before":700,"limit":50}
```

- `thread` is a task id, or `null` for the main line. In its place,
  `"kind":"note"` asks for the notes (R-102), and `"r":"<row type>",
  "row":"<id>"` for that one row of the group, with `before` 0 and `limit`
  1 (unit HM-3). `"kind":"board","req":"<requirement id>"` asks for the
  entries of one requirement, archived or not, and
  `"kind":"rev","entry":"<entry id>"` for the versions of one entry
  (`contracts/board.md` 2.6).
- `before` is a `pos` (`contracts/rows.md`): the answer holds rows with a
  lower `pos`, newest first. `before: 0` asks for the newest page; no `pos`
  is 0. For an older page the client sends the lowest `pos` it received.
  `limit` is at most 100.

`{"t":"fetched","re":3,"ok":true,"rows":[ … ],"more":true}`: the home stops
filling `rows` when the next row would exceed the message limit; `more`
says whether older rows exist. `rows` is `[]` when there is nothing and
never a `gone` marker, which has no `pos` (`contracts/rows.md`).

`sync` and `fetch` of a group that was deleted here are answered `deleted`
to a person who was in it, and those of a group that moved away, `moved`;
of any other group this node does not home, and of a deleted one to anyone
else, `not_found`; and a peer the group does not serve (section 8) is
answered `forbidden`.

### `live.put`, `live.watch`, `live.read` (requests), `live` (push)

What the AIs of a group say and do while they work: `contracts/live.md`. It is
read beside the rows: it has no `seq`, and neither `sync` nor `fetch` carries
it.

## 5. Commands

`{"t":"cmd","id":4,"env":{"p":"…","k":"…","s":"…"}}` is answered
`{"re":4,"ok":true}`, with the command's result fields where it has some
(`{"re":4,"ok":true,"num":14}`), or with an error
(`{"re":4,"err":{"code":"forbidden","msg":"…"}}`).

- The payload inside `env` names the command in its own `t`.
- A command that the receiver has already accepted gets the same outcome
  again, under the `re` of the new request, and has no second effect
  (`contracts/commands.md`, "Once only").
- A home command has `g`; a host command has `to`, the node's device id.
- When a requester receives a home command's reply, it has already received any rows changed by that command that its connection is still allowed to receive under its subscription.
- A home answers `moved` for a group that moved away, and `deleted` for a
  group deleted here to a connection whose device belongs to a person who
  was in it, before any check below and before the receipt: a repeated
  command for such a group is answered the same, not from its receipt.
- Otherwise a home answers with the first of these that fails, in this order: the
  envelope checks (`contracts/envelope.md` section 3); `g` is there, else
  `bad_request`. These leave no receipt. Then the receipt answers a command
  that was answered before. Then, with the outcome kept as the receipt: the
  type and, for `group`, `member`, `task`, `post`, `act`, `code`, `board`
  and `req`, the `op`, `kind` or `action` name a command, else
  `bad_request`, which is also the answer when that field is missing or when
  `t` or that field holds a `/`; the node is home to the group, else
  `deleted`, `moved` or `not_found` as for `sync` and `fetch` (section 4),
  for every command but `group create`; `as` and the signer
  (`contracts/commands.md`, "Who"); and what the command's own table says.
- A node allows at most 64 unanswered commands per connection; a command
  beyond that bound is answered `busy` immediately, leaves no receipt, and
  does not affect other connections or groups.

## 6. Inbox (home to host)

The home decides which AI must see what and queues an item per AI. By the
owner's decision of 2026-11-21 (no attack-and-defence code), an inbox item
carries a plain unsigned `item` object with no `env` signature, no `cause`,
no `g` and no `to`.

```json
{"t":"inbox","g":"Qm1…","items":[
  {"item":{"item":4411,"ai":"<member id>","why":"assign","task":"t12…","msg":"Zk3…"},
   "task":{"r":"task", …},"msg":{"r":"msg","kind":"task", …}}
]}
```

`item` is the plain item object, built by the home in the transaction that
queues it, and stored: what is sent later is what was decided then,
whatever the task has become; only a `jump` (R-72) still adds `jump: true`
to a stored item, under its number. It always has `item`, `ai` and `why`, and the
fields the table gives its `why`, each there exactly when the table says.
`ack.item` is `items[].item.item`. In `item`, `task` and `msg` are the ids
of those rows, and the optional fields are `task`, `msg`,
`jump`, `code`, `detail`, `req` and `entry`. Beside `item`, `msg` and `task` are optional
copies of the rows `item` names, taken when the item is sent, to build the
turn from (`msg.env` is the author's own envelope); `items` is `[]` when a
frame has none.

| `why` | `task` | `msg` | Other |
| --- | --- | --- | --- |
| `mention` | when the message is in a thread | the message | `jump`: `true` after the author's `jump` (R-72), and for a correction from the start (`contracts/commands.md` 1.3); else absent |
| `reply` | when the reply is in a thread | the reply | — |
| `assign` | always | the `task` message, for a task that starts (task-machine rows 1 and 2b, and a queued task that starts later); `re` of `task start` (row 2, a task that starts at once); absent when there is none | — |
| `resume` | always | — | — |
| `decided` | when the card names a task | the card | — |
| `confirmed` | — | the brief; or the meeting card that was skipped | — |
| `notice` | when the case is about a task | the message that records the case, when there is one; for `decision_asked`, the `decision` card the secretary is asked about | `code`; `detail` where the case has one (`contracts/task-machine.md` section 5); `req`, and `entry` where the case has one, for a case about a requirement (`contracts/board.md` 4.3) |
| `board` | the entry's task when the recipient is its assignee; else the recipient's oldest `active` or `paused` task of that requirement; else absent | — | `entry`, `req`, and `code`: `asked`, `answered`, `changed`, `unblocked`, `claim_free`, `vetoed` (`contracts/board.md` 5.4) |
| `meet` | — | the meeting card | `req` (`contracts/board.md` 6.3) |

- **What a host accepts (step 1).** The frame comes from the home of that
  group and `ai` runs here (owner's decision of 2026-11-21: no
  attack-and-defence code, so no item signature, no `cause` check and no
  `to` check).
- **Still current.** Whether it is still true is checked when the host
  **uses** it, after it has read the group's state on this connection. For
  a work item (`assign`, `resume`): the task is active and the AI is still
  its assignee. If not, the host refuses it (audit `refused`, then `ack`).
  A `notice` is delivered whatever the task has become. That holds for
  `decision_asked` too: the home deletes the item when its card leaves
  `asked` before it was acknowledged, and a secretary that still answers a
  card that was handed on meanwhile gets `conflict` from `answer_decision`.
  The home pushes a row change before the items it produces, and deletes
  items that a later change made pointless.
- The host answers `{"t":"ack","g":"…","item":4411}` when it delivers the
  item to the session or refuses it. The home deletes an acknowledged item
  only if the acknowledging connection is the item's host. On every `hello`
  from a host the home sends its unacknowledged items again, and an item
  that jumps as soon as it does. A host acknowledges an item it has
  delivered before, and an item that jumps replaces the one it holds under
  that number.
- A `meet` item goes to the AI's group session. A `board` item goes like a
  `mention`: to the session of its `task` when the AI has one, else to its
  group session. The entry and the requirement an item names are state
  rows, which the host holds before the item arrives; the frame carries no
  copy of them.
- What the host does with an item is in `flows/agent-turn.md`.

## 7. Host surface

Available when `welcome.owner` is true. In the code, node-level requests are
handled by `internal/node`, AIs and sessions by `internal/host`
(`architecture.md` section 8).

### `host.info` (request, then pushes)

The response to `{"t":"host.info","id":5}`, and a push whenever one of its
fields changes, carry the whole object. The push is the same object with `t`
and without `re` and `ok` (`contracts/conventions.md` section 3):

```json
{"t":"host.info","re":5,"ok":true,"device":"…","name":"workstation",
 "os":"darwin/arm64","version":"v0.3.1","exe":"/usr/local/bin/solodawn","open":2,"max_open":4,"offline":false,
 "update":null,"homes":[{"g":"Qm1…","home":"<device id>","name":"Website"}],
 "relay":{"used":3250000,"limit":52428800},
 "permissions":{"local_network":true,"incoming":true,"full_disk":false},
 "agents":[{"agent":"claude","cli_version":"2.1.311","account":"personal",
   "login_ok":true,"caps":{"day":{"unit":"turns","max":200}},
   "driver":{"accounts":["personal","team","api_key"],"takeover":"new"},
   "models":[{"model":"…","name":"…","efforts":["low","high"],"tier":"…"}],
   "defaults":{"model":"opus","effort":"high","tier":"strong","skills":"Go backend"},
   "groups":[{"g":"Qm1…","member":"<member id>","workspace":"/home/dev/website","level":3,
              "state":"working","task":"<task id>","queued":0,"watchers":[]}]}],
 "settings":{"retention_days":90,"idle_minutes":15,"default_level":3,"all_level3":false,"approvers":[]}}
```

- `homes`: the groups whose home this node knows, one entry per group: `g`,
  `home` (its home's device id), `name`. Step 2's `home.add` adds entries;
  the node keeps them in its settings under `homes` (`contracts/storage.md`
  section 2), so they survive a restart.
- `relay`: the `quota` answer of the rendezvous the node is connected to
  (`contracts/rendezvous.md` section 2), without its `t`; `null` while the
  node has no such answer. `account` is `null` until it
  is declared, by the owner or, for a CLI that allows one type only, by the node
  (R-50). `agents` lists every supported CLI found here.
- `permissions`: only from a node that runs from its macOS app (`contracts/local.md` section 11);
  no other node has it. `local_network`, `incoming` and `full_disk` say what macOS let the node do
  at its last check, each `true` or `false`, all three always there. Optional `helper` is `true`
  while the Full Disk Access drag panel helper process is running, and omitted otherwise (including
  when `full_disk` becomes `true`). The node checks permissions when it starts, at each
  `host.permit`, and when the drag panel exits; when `full_disk` turns `true` or the drag panel
  process exits, the node clears `helper`, probes permissions, and pushes `host.info` if
  `permissions` changed.
- `caps`: the agent's caps as `settings.set` sets them (`contracts/commands.md`
  section 2): `day` and `task` are optional, a cap that is not there is not
  set, and `{}` is an agent with none. `max` may be a fraction (`usd`,
  `window_pct`).
- `update`: `null`, or `{"version":"v0.3.2","status":"pending"}` after an
  update check (`contracts/local.md` section 9): `pending` when that version
  is installed and waits for a restart, `mismatch` when its file failed the
  checksum and nothing was replaced.
- `exe`: the absolute path of the node's own program. `driver` and `models`
  are those of `contracts/step-3/drivers.md` sections 6 and 10.3. `watchers`
  lists the people who hold a watch grant for that AI
  (`contracts/step-2/watch-team.md` section 5).
- `defaults`: optional; the defaults of that CLI on this node, once the owner has set them with
  `agent.defaults`, as four fields `model`, `effort`, `tier`, `skills`
  (`contracts/step-3/profiles.md` section 1a). The `external` entry never has it.
- In `groups`: `state` and `task` are the AI's derived state
  (`contracts/rows.md` section 2; `task` is optional), `level` is the level
  of its task sessions, and `queued` counts held items. `workspace` is the
  folder of that member's sessions, as the node keeps it
  (`contracts/local.md` section 7), always present. The Computers page
  shows it, and the folder list of a dialog marks with it the folders that
  are in use: one that an AI of the same group has says which AI and can be
  chosen; one that an AI of another group has says which group and cannot.

### `host.workspaces` (request)

Asked when a dialog needs it, never pushed:

```json
{"t":"host.workspaces","id":9,"agent":"claude"}
{"re":9,"ok":true,"workspaces":[{"path":"/home/dev/website","used":1763600000000}]}
```

- `agent` is one of the agents of `contracts/step-3/drivers.md`, or
  `external`; anything else is `bad_request`.
- `workspaces` lists the folders that CLI was used in on this computer,
  newest use first; `[]` when there is none, and always for `external`.
  `path` is absolute, resolved as `host.join` resolves a folder; `used` is
  the time of the newest session there, or `0` when the CLI gives no time
  (DSH: `contracts/local.md` section 7); the client then shows no time for
  that folder. Both are always present.
- Where the folders come from, what is left out and where the list is cut
  is in `contracts/local.md` section 7. A source that cannot be read gives
  `[]`, not an error.
- A folder that is not in the list is typed by the person; `host.join`
  judges every folder alike (`contracts/commands.md` section 2).

### `host.permit` (request)

Only a node that has `permissions` in `host.info` answers it; any other answers `bad_request`.
Asked by the Permissions card and the folder dialog, never pushed:

```json
{"t":"host.permit","id":7}
{"t":"host.permit","id":7,"open":"full_disk","lang":"zh-CN"}
{"t":"host.permit","id":7,"path":"/Users/me/Documents/site"}
{"re":7,"ok":true}
```

- Without `path`: the node checks the three permissions again, pushes `host.info` if `permissions`
  changed, then answers `ok`. For the next 3 minutes, and for as long as its drag panel is open, it
  checks every second and pushes each change.
- `open`, optional, also opens a page of System Settings on the node's screen: `local_network`,
  `incoming` or `folders`. `full_disk` shows the drag panel for Full Disk Access there, in the
  language `lang` (`zh-CN` or `en`; `permissions.helper` while it runs), and closes it when
  `full_disk` turns `true`. Any other value is `bad_request`.
- With `path`: the node resolves the folder as `host.join` does, with the same errors, and asks
  macOS for it. `ok` when the node may list the folder; `permission` when macOS refuses. The
  answer waits for the person's answer to the system's question.
- What is checked and how is in `contracts/local.md` section 11.

### `audit` (request)

Not in version 1: the audit list was cancelled, and a node answers an `audit`
request `bad_request`. Nothing reads the `audit` table over the data channel;
the table itself is in `contracts/storage.md` section 3.

### Terminal

- The browser pushes `{"t":"pty.resize","g":"Qm1…","ai":"<member id>","cols":120,"rows":32}`.
  `cols` and `rows` are at least 1 (`bad_request` below 1). A `pty.resize`
  only resizes an open pseudo-terminal. A resize received before it opens
  or after it has closed does not affect the next takeover.
- After the host accepted `takeover.start`, the browser opens a data channel
  labelled `pty:<g>:<member>`. Each message is a chunk of raw bytes. The
  host stops reading from the pseudo-terminal while the channel's send
  buffer is above 1 MiB. The channel closing, for any reason, is hand-back.
  A `pty:` channel whose label matches no open takeover, or a second channel
  for one that is already bridged, is closed.
- The host refuses `takeover.start` with `relay` and closes an open `pty`
  channel unless its own path is `direct` (`flows/connect.md` steps 8, 9).

## 8. What a node accepts from whom

| Peer is | Accepted |
| --- | --- |
| a device of the node's owner | everything: host surface, and home surface for groups homed here |
| a device that passed the pairing exchange and is not yet in the owner's log | `hello` and `devlog` only, until a log entry makes it an owner device (`flows/pairing.md`); any other request is answered `forbidden` |
| a device of another member of a group homed here (step 2) | home surface for that group, `live.watch` and `live.read` included; `devlog` |
| the host of an AI member of a group homed here | home surface for that group; `ack` for its own items and `live.put` for its own AIs |
| a joining peer: a device that passed the room exchange of an invitation or a code and is not yet a member (step 2) | `hello` (`groups: []`, `owner: false`, `join`), `devlog` for one person's log and `cmd` with a `join` for its group; every other request is `forbidden` (`contracts/step-2/people.md` section 5) |
| a device of a person who holds a watch grant on this host (step 2) | `hello`, `devlog`, `watch.start` and the `watch` channel of that grant (`contracts/step-2/watch-team.md` sections 3 and 4) |
| a device of a person who was in a group deleted here and is served by no other row | `hello` alone: the home answers `welcome` with `groups` `[]` and `deleted`, sends no device log, and closes the connection. The person learns that the group is gone and nothing else |
| anything else | the connection is not accepted (signalling was dropped) |

## 9. Error codes

| Code | Meaning |
| --- | --- |
| `version` | protocol version not supported |
| `bad_request` | payload does not match the contract |
| `bad_sig`, `unknown_device`, `not_for_me`, `stale` | envelope checks (`contracts/envelope.md`) |
| `forbidden` | this principal may not do this |
| `not_found` | the group, task, message, requirement or entry does not exist |
| `deleted` | the group was deleted; answered only to a person who was in it (`contracts/commands.md` 1.1) |
| `moved` | the group has another home, which the field `home` names (`contracts/step-2/export.md` section 3) |
| `conflict` | the target is not in a state that allows this |
| `paused` | the task is paused (`contracts/task-machine.md` section 2) |
| `limit` | a runaway limit refused it; `msg` names the limit |
| `relay` | not available on a relayed path |
| `busy` | the session cannot do this now, or the connection already has 64 unanswered commands in flight |
| `cli` | the CLI program failed; `msg` carries its error text |
| `secret` | host only: text from an AI matched the outbound secret check and was not sent (R-137) |
| `home_unreachable` | host only: the home of that group is not connected |
| `permission` | host only: macOS does not let the node use the folder that `msg` names (`contracts/local.md` section 11) |
| `internal` | the node itself failed; the cause is in its log, not in `msg` |

Every boundary failure maps to exactly one of the codes above `internal`;
any other failure is logged by the node and answered with `internal`.
