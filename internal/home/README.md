---
description: 'The home role of a node: how a signed command to a group is checked, answered once and turned into rows and inbox items; what a file adds to the tables of commands, timers and events, and what such a function may read and return; how the run loop applies them, one goroutine per group, and what it tells connected clients. Read it before adding a file to internal/home or calling the package from internal/node.'
kind: reference
---

# Home

## Summary

`internal/home` holds the rules of the groups a node is home to
([architecture](../../planning/architecture.md), section 2.1). This page covers its seam, `home.go`
and `check.go`: the state of a group in memory, the tables of commands, timers and events, the
checks every command passes before its function runs, and the receipt that answers a repeated
command. Every other file of the package adds to a table or builds on these types. The seam opens
no connection, keeps no clock and starts no transaction: it is given an envelope, a time, and the
reads and receipts of a transaction, and returns what to write.

The run loop, in the files whose names start with `run`, is "whoever runs the home": it owns the
states, the transactions, the clock and the connections ("The run loop" below).

## Use this capability

There is one kind of group: people and AIs, with no repository, branch, forge
or check command on its row. The home creates no branch, runs no check and
merges nothing: a task is work, then done. Each AI member has a `workspace`, the folder on its
host that its host resolved when it was added; the home stores the path as
sent and reads it for one rule, that one folder takes one task at a time
("Task commands" below).

`profile.go` validates the four optional AI profile fields. New AIs start
with the CLI default model and effort, tier `standard` and empty skills
unless the join supplies values, and store `follow` as sent. The home
checks their bounds, not which models or efforts a CLI offers; see
[profiles](../../planning/contracts/step-3/profiles.md) sections 1a and 2
for who may change profile fields and `follow`.

`external.go` validates the optional `tool` label for `cli: external`.
The label has 1–32 Unicode code points without control characters. The
joining host may supply it on `member/add_ai`; only the AI's owner may
change it with `member/set`, where an empty string removes it. Managed
AIs do not carry a tool label.

| Need | Entry |
| --- | --- |
| add a command | a function `func(s *State, c Command) (Result, *Refusal)` in a file of its own, and `Commands.Add(key, f)` in that file's `init` |
| read the payload in a function | `c.Decode(&p)`, with `p` the wire type of the command; the refusal it returns is the function's answer |
| ask who sent it | `c.Who`, `c.Who.Member()`, `s.Admin(c.Who)`, `s.Secretary(c.Who)`, `s.Hosts(c.Who, ai)` |
| change rows | `Result.Rows`, each made with `RowOf(row)` from a row type of `internal/proto` |
| queue or withdraw inbox items | `Result.Items`, with `Item.NotBefore` to hold one back and `Item.Jump` for one that jumps the queue from the start; `Result.Retire`; `Result.Jump` to send some again as jumps |
| change something that is no row | `Result.Writes`, values with `Put(tx)` |
| have every peer pushed its `groups` again | `Result.GroupsChanged` |
| show the group an accepted device-log entry | a `proto.DeviceRow` in `Result.Rows`; `Commit` applies its entry to the state's log |
| do after a commit what a pure function cannot, such as a Web Push | a function `func(s *State, res Result)` and `After.Add(name, f)` in its file's `init` |
| know in a hook which devices are connected | `s.Online[device]` |
| answer with result fields | `Result.Answer.Num`, `.ID`, `.Replaced`, for `invite` `Result.Link` and `Result.Expires`, for `invite` `person` `Result.Answer.Expires` (which the receipt keeps), for `invite` `list` `Result.Invites`, and for `code` `Result.Code` and `Result.Expires` |
| create or replay an invitation | `Result.InviteBy` (the inviting admin's member id) with `LoopConfig.Invite` (`Inviter`) |
| make, end or show the group's invitation code | `cmd_people.go`: `code/new`, `code/off`, `code/show`; `c.Code`, the open code that the loop reads in the command's transaction; `Result.CodeChanged` with `LoopConfig.CodeChanged`, called after the commit |
| invite a person by account, withdraw or list those invitations | `cmd_people.go`: `invite` with `op` `person`, `off` or `list`; `c.Invited`, the group's open invitations by person that the loop reads in the command's transaction; `Result.CodeChanged` with `LoopConfig.CodeChanged` |
| handle a joining connection | `c.Joining`, attached with `conn.SetJoining(fn)` on `Loop`, with `Joining.Code` on a connection that came by a code and `Joining.Person` on one that an invitation by person admitted; `Result.InviteUsed` marks consumption |
| admit or remove a person, or change their role | `cmd_people.go`: `join`, `member/add_person`, human `member/set` and `member/remove` |
| have the node drop a removed person's device log | `Result.Forget` (their user id) with `LoopConfig.Forget`, called after the commit and before the `groups` push |
| check another group's membership in a transaction | `Disk.OtherMember(user)` excludes the current group |
| read the device log the node holds of a person | `Disk.DeviceLog(user)`: its entries in the order of their versions, none for a person the node does not know |
| refuse | `&Refusal{Code: "conflict", Msg: "…"}`, with a code of [datachannel](../../planning/contracts/datachannel.md) section 9 |
| read a message, a note, a thread, the pending cards, the queued items | `c.Disk` in a command, the `Disk` argument of a timer or a handler |
| add a rule that the clock sets off | a function `func(s *State, d Disk, now int64) Result` and `Timers.Add(name, f)` in its file's `init` |
| add a rule for an event outside the commands | a function `func(s *State, d Disk, now int64, event any) Result` and `Events.Add(name, f)` in its file's `init` |
| take a `cmd` from a connection | `Commands.Apply(s, disk, tx, env, now)` inside the command's transaction, then `s.Commit(result)` once it is committed, and `result.Frame(re)` for the answer |
| run a timer or a handler | `s.Seal(f(s, disk, now, …))` inside a transaction, then write and `s.Commit(result)` as for a command |
| finish any result | after `s.Commit(result)`, every hook of `After`, on the goroutine of the group |
| know whether a device may use the home surface of a group | `s.Serves(device)` |
| run the home of a node | `StartLoop(LoopConfig{…})` with `NodeTables()`; `Close` before the store is closed |
| connect a client | `loop.Attach(device, client)` returns its `*Conn`; `loop.Detach(conn)`; `conn.Gone()` |
| hand in a `cmd` frame | `loop.Cmd(conn, re, env)`; the answer is sent to the connection |
| answer a `hello` | `loop.Welcome(conn, build)`: `build` makes the `welcome` frame from the groups of the peer |
| read a group and subscribe (`sync`) | `loop.Sync(conn, req)`; queues `reset` when needed, `rows` and `synced`, then pushes changes after the cut |
| answer a `fetch` frame | `loop.Fetch(conn, req)`; the answer is sent to the connection |
| send a host its inbox items, on every `hello` | `loop.Inbox(conn)` |
| record a host's `ack` | `loop.Ack(conn, req)` |
| run the timers by hand, or tell the home of an event | `loop.Tick(now)`, `loop.Event(name, event)` |
| expire old store data in a transaction | `Retain(tx, now)` |
| mark a disconnected host's AIs offline | `HostOfflineEvent`, fired by `Loop` when a device's last `Inbox` connection ends |
| move a task | `Step(task, event)`: one task row and one `Event` in, the row and its `Effects` out ("The task machine" below) |
| read the group board in a function | `s.Reqs` and `s.Board`: the requirements, and the written entries of those that are not archived ("The group board" below) |
| add a rule that follows from what any result changed | a function `func(s *State, c *Command, d Disk, now int64, res Result) Result` and `Finishers.Add(name, f)` in its file's `init`, under one of the four names of "The group board" |
| write an entry, a requirement or a notice about one | the helpers of "The group board": `boardNew`, `boardNext`, `boardClose`, `reqNew`, `reqGeneral`, `reqPut`, `reqNotice` |
| push to a client | the `Client` interface |

Joining an existing person writes no rows and does not consume the invitation. Removing a
person retires their AIs and group devices and drops the group's in-memory device log. Only the
last local membership deletes the node-wide device log and push subscriptions.

## Contract

**Keys.** The table holds one function per key: the payload's `t`, followed by `/` and its `op` for
`group`, `member`, `task`, `code`, `board` and `req`, its `kind` for `post`, its `action` for `act`. `note`, `note_edit`, `forget`,
`jump` and `push` are keys by themselves. The `/` of a key is made by the seam and by nothing in
a payload: a `t`, or an `op`, `kind` or `action`, that holds a `/` names no command, and neither
does one of those eight types without its field. `Add` panics when a key is given twice.

**Order of checks.** `Apply` answers with the first check that fails
([datachannel](../../planning/contracts/datachannel.md), section 5):

1. the envelope checks of [envelope](../../planning/contracts/envelope.md) section 3, with their
   own codes; a device is known when a log in `State.Logs` holds it as valid or when the connection
   carries a non-nil `Joining` ([people](../../planning/contracts/step-2/people.md), section 3),
   and a `to` must be `State.Home`;
2. `g` is `State.ID`, else `bad_request`;
3. the receipt: a command answered before gets that outcome and nothing runs, except a succeeded
   `invite` without `op` (a link), which asks `Inviter.ReplayInvite` and answers with the original `link` and `expires`
   while the invitation is open, or `conflict` otherwise;
4. the payload names a key, and the key is in the table, else `bad_request`;
5. on a joining connection (`c.Joining != nil`), only `join` with `c.Joining.Group == State.ID`, or
   any `join` when `c.Joining.Person` is set, is accepted (`forbidden` otherwise), then `State.Group.ID` must exist (`not_found` otherwise), `as`
   must be absent (`bad_request` for non-text or empty, `forbidden` when present), and `c.Who` gets
   `Device` plus `User` and `Human` when the signer is valid in `c.Joining.Log`; on an ordinary
   connection, the group exists (`not_found` otherwise; only `group/create` reaches its function
   without one);
6. `as`, when there, is a text that is not empty, else `bad_request`, and names an AI whose
   `host` is the signer, else `forbidden`;
7. the signer's person is a member of the group, or, for `group/create` on a group that does not
   exist, this node's owner, else `forbidden`;
8. the function, then `cftFinish` and the finishers ("The group board" below) on what it returned;
9. no row of its result is above the size limit of a row, else `bad_request`.

Checks 1 and 2 leave no receipt. From check 4 on, the outcome is written as the receipt, a refusal
included, with the command's own `ts`. Owners and admins can `invite`; the command writes no rows.
For an accepted `invite` (`Result.InviteBy` not empty), the
home calls `Inviter.Invite(group, by, signer, nonce)` (on a `Loop`, on the group's goroutine outside
`Store.Write` before writing the `{ok: true}` receipt, so an `Invite` error leaves no receipt and
never deadlocks `Store.Write`), and carries `Link` and `Expires` on `Result` without storing them in
the receipt. On a joining connection, when an accepted command commits on `Loop`,
`Joining.Admit(res.InviteUsed)` runs before the `ok` answer frame is queued, but never for an
answer replayed from a receipt (`seamDeferred.again`): a `join` sent again with its old nonce
admits nothing. A repeated refusal
is answered with its code and a fixed `msg`, because a receipt holds no sentence.

**The invitation code** ([people](../../planning/contracts/step-2/people.md) 2.6). `code` is by an
admin, else `forbidden`. `new` takes `hours` from 1 to 168 (`bad_request` otherwise), creates a
secret (`identity.NewSecret`), and writes it with the admin's member id and its end to the group's
entry of the setting `invites` (`store.Tx.SetInvite`), which replaces the code that was open;
`off` writes the end of the entry; `show` reads `c.Code`. `new` and `show` answer `code` (with
hyphens) and `expires` in `Result.Code` and `Result.Expires`, which the receipt does not hold, so
a repeat is `ok` with no field. On a `Loop`, every command's transaction reads
`store.Tx.Invites(now)` into `c.Code`, so an entry whose end is reached counts as none. A `join`
on a connection whose `Joining.Code` is set is open while that secret is `c.Code.Secret`, and
`member_joined` names `c.Code.By`; `Joining.Open` and `Joining.By` are not read for it, and
`Result.InviteUsed` is false: a code is not used up. A `member remove` by another than the person
removed also ends the code. `new`, `off`, that removal, and a move (`Loop.ExportGroup` with a
destination) set `Result.CodeChanged` or call `LoopConfig.CodeChanged(group)` after the commit, on
the group's goroutine and outside `Store.Write`: the node reads the entry and hosts or leaves the
code's room. A call when nothing changed is harmless.

**Invitations by person** ([people](../../planning/contracts/step-2/people.md) 2.2 and 2.7). `invite`
with `op` is by an admin, else `forbidden`; an `op` other than `person`, `off` or `list` is
`bad_request`. On a `Loop` the transaction of an `invite` or a `join`, and of no other command,
reads `store.Tx.Invited(now)` into `c.Invited`, the group's open invitations by person, oldest
first; one whose end is reached counts as none. `person` checks the form (`user` and each of 1 to 16 `devs` a device id, `name` 1 to 64
characters, `acct` as for `member set`; `bad_request` otherwise), is `conflict` when the person is a
member, when the home holds their device log (`Disk.DeviceLog`: a member of another group here,
whom `member add_person` adds) or when the group has 12 open invitations of other people, and writes the group's list of the
setting `invited` (`store.Tx.SetInvited`) without that person's earlier invitation and with the new
one: id the command's `n`, `by` the admin's member id, `expires` 7 days on, which is answered in
`Result.Answer.Expires` and so kept in the receipt. `off` writes the list without the invitation of
that `id`, and changes nothing when there is none. `list` answers `Result.Invites`, `[]` when none is
open; the receipt holds only that it succeeded. Every way in (`peopleEnter`: a `join` by link, code
or invitation, and `member add_person`) and every removal end the person's invitations by person
to the group (`store.Tx.EndInvited`), so a removed person does not come back on one they never
used. A `person`, an `off` that ended one and every way in set `Result.CodeChanged`, so the node
reads the invitations again. A `join` on a connection
whose `Joining.Person` is set is open when an invitation in `c.Invited` names both the signer among
its `devs` and the person of the presented log as its `user`: a device under another person is
`forbidden`. Its `member_joined` names that invitation's `by`, and the accepted `join` writes the
list without it. `Joining.Group`, `Open` and `By` are not read for it.

**Who.** `Who` carries the signer, the person whose log holds it, that person's member id and the
AI of `as`. A signer without `as` is a person and, where a command's table names a host, also that
host; the function asks for the one its table names. `Admin` and `Hosts` are false for a command
that carries `as`; `Secretary` is true only for one that does. `Who.Human` is empty only in
`group/create`.

**Functions are pure.** A function reads `s` and `c` and calls nothing but `c.Disk`. It does not
change the state, read a clock (the home's is `c.Now`, the signer's `c.Timestamp`) or touch the
store, and checks its own table row, including who may send the command. A timer and a handler are
pure in the same way.

**Rows.** `Apply` numbers the rows of a result in order, from `State.Seq + 1`, by `State.Seal`. A function leaves
`seq` as it is. In a message or a note it creates it leaves `pos` at 0, and `Apply` sets it to the
row's first `seq`; a row that has a `pos` keeps it. `Row.Value` returns the row as its `proto`
type; `Row.Put` writes it through `store.Put`. The caller takes `NextSeq` from the store once per
row: the two counters move together.

**Sizes.** A result that holds a row above 16 KiB, or a card above 12 KiB that it creates, is
refused as a whole by `State.Seal` with `bad_request`, and the `msg` names the size and the limit
([conventions](../../planning/contracts/conventions.md), section 4). The size is that of the row's
JSON without HTML escaping, with its `seq` and `pos` set. A card is a message whose `state` is not
`null`; it is being created when its `pos` is its `seq`.

**State.** A `State` holds the group row, the member rows of people and of AIs, the task rows, the
requirement rows (`Reqs`) and the written entries of every requirement that is not archived
(`Board`), the last sequence number and the last task number, and beside them this node's device
id, its owner's user id and the device logs by user id. `Wakes` is the place for the count of the wake-up cap:
by AI, when each item of the last hour was sent. `Online` is the set of devices that have a
connection to this home now, for a hook to read. The seam only keeps these two places: whoever
sends the items keeps `Wakes`, whoever runs the home keeps `Online`, and the goroutine of the
group owns both, like the rest of the state. `Commit` takes the group, member, task, `req` and
`board` rows of a result, drops a member whose row became a `gone` marker, drops the entries of a
requirement whose row arrives archived, raises `Num` to the highest task number and moves `Seq`
past the rows. It does not hold messages, notes or the versions of the board (`rev`). `Commit` is called once per
result, after its transaction is committed and before the next `Apply` or `Seal`: a `State` is
used by one goroutine, the group's.

**Device logs.** The logs of a `State` are its own values: no other state and no other goroutine
holds them. `Commit` applies the entry of each `device` row of a result to the log of its person,
and starts a log with a person's first row, so a device is known to the group, or no longer known,
from the row that says so. The same entry in a row again changes nothing. An entry that the log
refuses, or an `add` entry for a device already valid in another person's log (`State.deviceTaken`),
is skipped: it makes no device known, leaves the log as it was and starts no log. Its row
is still a row of the result, written and numbered like the others.

**Disk.** `Disk` reads what a home keeps on disk only: one message, one note, a page of a thread
newest first, the pending cards oldest first, the unacknowledged inbox items oldest first. A `Disk`
belongs to one transaction of the store and to one call: it is an argument of `Apply`, which puts
it into the `Command`, and of a timer or a handler. `Apply` runs on the store's writer, where a
read outside that transaction would wait for it. Its methods return no error. An implementation
that fails to read must make the call fail.

**Finishers.** `Finishers` holds the rules that follow from what any result changed, under the
four names `board`, `meeting`, `stage` and `cost`. `State.finish` runs them, in that order, on
every result before it is sealed: `Apply` after the function of a command and `cftFinish`, and
whoever runs a timer or a handler on what it returned. "The group board" below has the contract.

**Timers and events.** `Timers` and `Events` hold the rules that no command selects, under names
their files choose. A `Timer` gets the state, a `Disk` and the home's time; a `Handler` also gets
the event, a value that the unit of that kind of event defines. Both return a `Result`, which
`State.Seal` numbers and measures as `Apply` does for a command; a refused result has no rows.
The seam runs neither table: whoever runs the home does, in a transaction per result.

**After a commit.** `After` holds hooks, `func(s *State, res Result)`, for what a pure function
cannot do. Whoever runs the home calls every hook after each `Commit`, on the goroutine of the
group, with the result of a command, a timer or an event and the state that now holds it, which
includes `Online`. The seam calls none.

**Other writes.** A `Write` in `Result.Writes` is a change that is no row. The function only
returns it; the caller of `Apply` calls its `Put` in the command's transaction, after the rows.
`Result.GroupsChanged` asks the caller to push every connected peer its `groups` again once the
result is committed.

**Items.** An `Item` is an inbox item before the home numbers it: the AI, the `why`, and the fields
[datachannel](../../planning/contracts/datachannel.md) section 6 gives that `why`, `Req` and
`Entry` for an item of the board among them. `NotBefore`
holds an item back until that time. `Retire` lists queued items, by id, that the change made
pointless, and `Jump` those that jump the queue.

**Errors.** `Apply` returns an error only when a receipt could not be read or written. The caller
drops the transaction and answers `internal`.

**Client.** A `Client` is what a home answers and pushes to: `Send(frame)` and `Done()`. A
`peer.Connection` has both. The device a client was authenticated for is given beside it.

**One package, many files.** Every unit of the home adds files to this package, so an unexported
name is taken for all of them. The seam takes `wireRow`, `typedRow`, `rowLimit`, `cardLimit`,
`rowFits`, `sizeLimit`, `refused`, `repeated`, `addOnce`, `keyCreate`, `keySelector` and
`finishOrder`. The seam of the group board (`req.go`, `req_stage.go`, `board_rows.go`) takes the
names that start with `req` and `board`, and `settled`, `takesPart`, `repoOK`,
`activity`, `stateAfter` and `holdBoard`, and its test functions start with `TestReq`,
`TestBoard`, `TestStateAfter`, `TestSettled`, `TestActivity`, `TestTakesPart`,
`TestRepoOK` and `TestFinishers`. That set is closed: no other file adds a
name that starts with `req` or `board`, and each file that builds on the seam has a
prefix of its own ("The group board" below). Its tests
are in package `home_test` and use only what is exported. The task machine takes the names that
start with `task`, `step`, `wait`, `item` and `states`, and `workItems` and `byAssignee`;
its tests take the names that start with `mc` and `machine`. The run loop takes the
names that start with `run`, and its tests those that start with `run` and `Run`; it exports
`Loop` with its entries, `LoopConfig`, `StartLoop`, `Tables`, `NodeTables` and `Conn`. The inbox
takes the names that start with `inbox`, its tests too, and its test functions start with
`TestInbox`. Groups and members take the names that start with `grp` and `mem`, their tests too,
and their test functions start with `TestGroup` and `TestMember`. The briefs take the
names that start with `brief`, their tests too, and their test functions start with `TestBrief`.
The task commands (`cmd_task.go`) take the names that start with `tsk`, their tests too, and their
test functions start with `TestTaskCmd`. The posts of HM-6 take the names that start with `post`,
their tests too, and their test functions start with `TestPost`; the notes and `forget` take the
names that start with `note`, their tests too, and their test functions start with `TestNote`;
the knowledge base (`kb.go`) takes the names that start with `kb`, and its test functions start
with `TestKB`.
The cards take the names that start with `card`, their tests too, and their test functions start
with `TestCard`. Device-log events (`ev_device.go`) take the names that start with `dev`, and their
tests start with `TestDevice` and `dev`. Sync takes the names that start with `syn`, its tests too,
and its test functions start with `TestSync`; it exports `Loop.Sync`. `fetch.go` exports `Fetch`
and `Loop.Fetch`, takes the names that start with `fet`, its tests too, and its test functions
start with `TestFetch`.
`export.go` exports `Loop.ExportGroup` and `Loop.ImportGroup`. The home answers `cmd`, `sync`,
and `fetch` for moved groups with `moved` and the destination device ID from the `moved` map
loaded by `StartLoop`. A move ends the group's invitation code and its invitations by person: the
store deletes its entries of `invites` and `invited` in the move's transaction, and the loop calls `LoopConfig.CodeChanged`; a copy does
neither. In the import's transaction the home writes the `device` rows that the group
lacks of its people's logs in `device_log` (`importDevices`): this node may have accepted entries that
the file does not hold.
The reports (`cmd_report.go`) take the names that start with `rep`, and their test functions
start with `TestReport`. The summaries (`cmd_summary.go`) take the
names that start with `sum`, their tests too, and their test functions start with `TestSummary`.
Host events (`cmd_hostev.go`) take the names that start with `hev`, their tests too, and their test
functions start with `TestHostEv`; the file exports `HostOfflineEvent`.
Group pause and resume (`cmd_pause.go`) take the names that start with `pau`, their tests too, and
their test functions start with `TestPause`. The calls (`cmd_call.go`) take the names that start
with `cal`, their tests too, and their test functions start with `TestCall`. Thread rounds, queue jumps and the quiet-task timer (`rounds.go`) take the names that
start with `rnd`, their tests too, and their test functions start with `TestRounds`. Retention
(`retention.go`) takes the names that start with `ret`, exports `Retain`, and its test functions
start with `TestRetention`.
The step-2 people seam (`people_seam.go`) takes the unexported names that start with `seam` and
`keyInvite` / `keyJoin`, and exports `Joining` (with `Code` and `Person`), `InviteLink`,
`Inviter` and `(*Conn).SetJoining`. Group people handlers (`cmd_people.go`) take the names that
start with `people`, their tests too, and their test functions start with `TestPeople`. Confirmation
gating and role cards (`cmd_confirm.go`, `cmd_confirm_task.go`) take `cfm` and `cft`, their tests
too, and their test functions start with `TestConfirm` and `TestRole` (plus
`TestNewRoleAuthorityAndDuplicates`, `TestFinishedTaskWritesNoCardAgain` and
`TestTaskItemWithoutRowsIsGated` in `cmd_confirm_task_internal_test.go`). Web Push (`webpush.go`) takes the names
that start with `wpush`, its tests too, and its test functions start with `TestWebPush`.
Style presets (`preset.go`) take the names that start with `preset`, their tests too, and their test
functions start with `TestPreset`.

## The run loop

`StartLoop` reads every group from the store and starts one goroutine per group, which owns that
group's `State`. Everything that changes a group is a job of its goroutine, done strictly in the
order it was handed in; two groups run side by side.

**Loading.** A group is one that has a `group` row. Its state is the owner's device log as
`LoopConfig.Logs` gives it, then the group's state rows (`store.Tx.StateRows`: the `group`,
`member`, `device`, `task` and `req` rows, and the `board` rows whose requirement is not
archived) in the order of their sequence numbers,
then its device rows in the order of their versions, then the two counters of `grp`. The device
rows go by version because that is the order in which `Commit` applied their entries: a row that
was written again has a later sequence number than the entry after it, and by sequence number a
revoked device would be valid again after a restart. `Seq` is the stored counter, `Num` the higher of the stored counter and the task rows. A
store that cannot be read, or a state row that does not decode, starts no loop.

**One result, one transaction.** A command, a timer and an event go the same way:

1. In one `Write` of the store: `Commands.Apply`, or `State.Seal` of what a timer or a handler
   returned after `State.finish` ran the finishers on it, with a `Disk` of that transaction; then the rows, each under the next `NextSeq`,
   which must be the number `Seal` gave it; the task counter (`RaiseNum`, to the highest `num`
   among the rows); the items; the retirements; the other writes.
2. If anything failed, a read of the `Disk` included, the transaction is dropped, the failure
   goes to `LoopConfig.Report`, a command is answered `internal`, and the state is as before.
3. Otherwise, for a result that holds something: `State.Commit`, the count of the wake-up cap,
   every hook of `After` in the order of their names, the group's view (what `Groups`, `LogUsers`
   and a welcome read), the row pushes, the answer, the other pushes. The view goes before the
   answer, so whoever has the answer reads the groups the result left.

A result that holds nothing only gets its answer: a refusal (whose receipt is committed), a
command answered from its receipt, a timer with nothing to do. It reaches no hook. A timer's or a
handler's result that `Seal` refuses is reported and changes nothing.

**Groups that do not exist.** A command for a group without a goroutine starts one, with a state
that knows the owner's log only, so that `group create` can run there. If the group still does
not exist when that goroutine has no job left, it ends and the loop forgets it. A command whose
payload has no `g` is answered where it arrives, by the checks that leave no receipt, in their
order; only the owner's devices are known to that answer.

**Timers and events.** `Tick(now)` runs every timer for every group that exists, in the order of
their names, each in a transaction of its own; with `LoopConfig.Every` the loop calls it by
itself. `Event(name, event)` runs that handler for every group that exists; the handler returns
an empty result for a group the event does not concern.

**Pushes** ([datachannel](../../planning/contracts/datachannel.md), sections 3, 4 and 6). After
the answer, in this order:

1. `rows`, to each connection that watches the group (`Sync`): all rows of the result, or with
   `state_only` the `group`, `member`, `device`, `task`, `req` and `board` rows, markers of those
   types included, and never a `rev` row (`runStateRows`; a home writes no entry of an archived
   requirement, so the type says it).
   A frame takes rows up to 61,376 bytes; the rest follows in further frames. A connection that
   would get no row gets no frame. A connection whose device the group no longer serves
   (`State.Serves`, on the state that holds the result) stops watching with that result and is
   not pushed its rows: a revoked device and a member who left read nothing more on a connection
   that is still open ([datachannel](../../planning/contracts/datachannel.md), section 8). Only
   the hosts of a person whom the result removed (the connections that take inbox items) are
   pushed its state rows, as their last ([people](../../planning/contracts/step-2/people.md) 2.4).
   A connection watches again only through `Sync`.
2. `groups`, to every connection that has had its welcome, when the result has `GroupsChanged`:
   the groups that exist and whose `State.Serves` holds for the connection's device, in the
   order of their ids, `[]` when there are none.
3. The inbox items the result queued or that jump, to the connections that take them and whose device the
   group serves. So a row change reaches a host before the items it caused.

**Welcome.** `Welcome(conn, build)` reads the list of groups for the connection's device, has
`build` make the `welcome` frame from it and queues that frame, in one step under the lock that
also orders the `groups` pushes; and a connection is pushed `groups` only once it has had a
welcome. So no `groups` push comes before the welcome, and none that is older than the welcome
comes after it. A node calls it for every `hello`. `Groups(conn)` reads the same list without
queuing anything; a frame built from it can be older than a push that is already queued.

**Inbox items.** An item is stored in the transaction of its result as a plain wire `proto.Item`
JSON in `inbox.env`, for the host of its AI as that result leaves the member rows; an item for a
member that is no AI fails the transaction. `Inbox(conn)` makes a connection the taker of the
items of its device: it is sent every item that is due now, also those it was sent before, and
from then on each item when it is queued or when its `NotBefore` has passed, which the loop looks
at on a tick. Due items for one connection are sent in `proto.Inbox` frames packed up to 61,376
bytes (`runRoom`), in queue order, each carrying live copies of the `msg` and `task` rows the item
names when sent ([datachannel](../../planning/contracts/datachannel.md), section 6). `Ack(conn, req)` deletes `req.Item` in `req.Group` when `conn`'s device is the item's host. Each delivery reads the queue from the store, so an
item that was acknowledged or retired is not sent again. An item of `Result.Jump` keeps its number,
gets `jump: true`, loses its `NotBefore` and is sent again to every connection that takes it. A queue that cannot be read is reported
and read again on the next tick. An item that cannot be made into a frame is reported and left out,
once for each connection until its next `Inbox`, and the other items are sent.

**Fetch.** `Fetch(conn, req)` answers a `fetch` request
([datachannel](../../planning/contracts/datachannel.md), section 4): a page by `kind` (`note`,
`preset` or `kb`) when `Kind` is set, one live row when `Row` or `RowID` is set, or a page of a task's
thread or of the main line (`Thread` nil) otherwise. Of the board
([board](../../planning/contracts/board.md) 2.6), `kind: board` with `Req` is a page of the
entries of that requirement, archived or not, and `kind: rev` with `Entry` one of the versions of
that entry, both by `pos`, newest first (`store.Snapshot.PageBoard`, `PageRev`); `Req` is there
exactly with `kind: board` and `Entry` exactly with `kind: rev`, in a request for one row too
(`fetNamed`, `bad_request` otherwise). The home does not ask whether the requirement or the entry
exists: a page of nothing is empty. Paged reads require `Limit` in 1..100 and
`Before >= 0` (`bad_request` otherwise). With `kind: kb`, a non-nil `Query` turns the page into a search: it requires `Before` 0 and a non-blank query (`bad_request` otherwise) and returns the matching documents best first (`kbSearchOK`, `store.SearchKB`). On the goroutine of the group (`ask`), it checks that the
connection is still seated, that the group exists (`not_found` otherwise) and serves the
connection's device (`forbidden` otherwise), opens and closes a `store.Snapshot`, packs page rows
with `runBatches` within the 61,440-byte `ctl` limit
([conventions](../../planning/contracts/conventions.md), section 4) without `gone` markers, and
queues the `fetched` or error answer on `conn`.

**Live work.** `live.go` answers the three requests of
[live work](../../planning/contracts/live.md): `LivePut(conn, req)`, `LiveWatch(conn, req)` and
`LiveRead(conn, req)`. They wait for the group and refuse as `Fetch` does, with the same codes
(`askHome`, `fetAdmit`). `LivePut` keeps the steps of the AIs whose `host` is the connection's
device in the table `live` of the store and leaves out the others and those it has. In the same
transaction it writes `fix` on the corrections that the new steps name (`liveFixes`): a `text` with
`body.at` that mentions the AI of the step. The edits of the turns that had it add up there, from
the `fix` the row has (`liveFix`); a step comes in once, so none is counted twice. No finisher runs on these rows, and a row without room
for its `fix` stays as it was while the steps are kept. Then the new steps are pushed without their
`more`, then the rows, then `LivePut` is answered. A connection watches from its `live.watch`
(`runSeat.live`), apart from what `Sync` subscribes it to. `liveTell` works out who watches after
each `live.watch`, after each result that changed something and when a connection ends: one whose
device the group no longer serves stops watching there, and when the list of people differs from
the one last told (`runGroup.who`), the others are pushed it. `LiveRead` reads a snapshot and packs
its page as `Fetch` does (`fetRun`, `fetCut`). The file and its tests take the names that start
with `live`, its test functions start with `TestLive`, and `features/home_live.feature` holds the
scenarios.

**The wake-up cap.** `inboxPace` enforces `limits.wakes_per_hour` before items are written, and
`State.Wakes[ai]` holds one time for each item under the cap queued for that AI: when the item is
due, which is the home's time when its result was committed, or its `NotBefore` when that is
later. Once an AI has `limits.wakes_per_hour` due times after `now - 3600000`, each further item
gets `NotBefore` at least one hour after the oldest of the last `wakes_per_hour` times. A
`watch` item is for the AI's host rather than a session, and a `reply` answers a call
that may be waiting, so they neither wait on nor count toward `wakes_per_hour`. Neither do the
items of a person's command: `seamCommand` sets `Result.byPerson` when the signing device hosts no
AI of the group (`inboxByPerson`), so a message, a decided card, a confirmed brief, a resume or a
`jump` goes at once. Sending an item again, on a hello after a reconnect or to a second
connection of its host, counts nothing, and so does a host that was not connected when the item
became due. Retiring or acknowledging an item does not take its time back. The count is in memory
and starts again with the loop, as the contract says; items sent again after a restart count
nothing.

**Online.** `State.Online[device]` is true from `Attach` until the last connection of that device
is gone, in every group, also for a device that the group does not serve. `Gone()` is closed
after every group has been given the job of forgetting the connection, so a command handed in
after it finds the device offline.

**Connections.** `Attach(device, client)` gives a `Client` a queue of its own and one goroutine
that sends from it, so the goroutine of a group never waits for a client. No frame is ever left
out, because a client's rows must have no gap. Instead, a connection is given up when its client
returns an error from `Send`, or when 1,024 frames wait for it: nothing more is sent, every group
forgets it, `Gone()` is closed, and the client is closed if it has a `Close` method, as a
`peer.Connection` has. The client then connects and reads again. A client that is done
(`Done()`) and one that the node detaches are forgotten in the same way and not closed. When the
last connection that took inbox items (`Inbox`) for a device ends, the loop runs `HostOfflineEvent`
for that device. A client's `Send` must return once the client is done or closed.

**For the node and the local link.** A loop is started with a `LoopConfig`: the store, the node's
device id, its owner's user id, the tables, and `Logs`, which returns the node's verified log of a
person as a value of its own (a second `identity.Replay` of the entries, not the log the node
keeps), or nil. `Now`, `Report`, `Forget`, `CodeChanged`, `Every` and `PushClient` may be left out:
the machine's clock, the standard logger, nothing, nothing, no ticks but `Tick`, and a hardened Web
Push HTTP client that refuses redirects and dials only public IP addresses. A connection goes through four entries, the same for a
`peer.Connection` and for the local link of a host on the same node:

1. `conn := loop.Attach(device, client)`, once the device is authenticated.
2. For each frame the client sends, the entry of its type: for `hello`,
   `loop.Welcome(conn, build)`, where `build` gets the `groups` of the welcome and returns the
   whole frame from values the node has ready, and never a `Send` of the node's own, and after it `loop.Inbox(conn)` for a host;
   `loop.Cmd(conn, re, env)` for `cmd`, with the `id` of the request as `re`;
   `loop.Sync(conn, req)` for `sync`; `loop.Fetch(conn, req)` for `fetch`; and `loop.Ack(conn, req)` for `ack`.
3. The loop calls `client.Send(frame)` for every answer and push, one at a time, in order. The
   answer to a command is a frame like the others and comes after the frames queued before it.
   So a `Send` must not wait for something that the sender of a command holds while it waits for
   its answer.
4. `loop.Detach(conn)`, or the client's `Done()`. `conn.Gone()` tells the node that the loop
   gave a connection up; the node need not detach it then. `Detach` drops the frames that still
   wait but does not wait for the one being sent: a `Send` may still be running when it returns.
   Only `Close` of the loop waits for the sending goroutines; a client that must know that
   nothing more arrives waits for that `Send` itself, as `node.LocalLink.Close` does.

**Who may call what.** `Cmd`, `Detach`, `Welcome`, `Inbox`, `Tick`, `Event` and `Groups` never
wait for a group and may be called from anywhere. The `build` of a `Welcome` runs under the lock
of the loop: it only puts the frame together from the list of groups and from values the node
worked out before it called `Welcome`, such as `time` and `addrs`. It takes no lock, waits for
nothing and calls nothing, the loop least of all; a `build` that waits for a lock of the node
which another goroutine holds while it calls `Cmd` waits for ever. The loop calls `LoopConfig.Logs`, `Now`,
`Report`, `Forget` and `CodeChanged` on the goroutines of its groups, and `Logs` and `Now` also on the caller of `Cmd`:
none of the five may wait for a lock that is held around a call of `Attach`, `Sync`, `Fetch`, `Ack`,
`Close` or `Cmd`, and none may call those. `Attach`, `Sync`, `Fetch`, `Ack` and `Close` wait for the
groups: they must not be called on the goroutine of a group, which is where a hook runs, or on the
store's writer, which is where the function of a command, a timer, a handler, a `Disk` and a
`Write.Put` run. A client's `Send` runs on the goroutine of its connection and may call every
entry except `Close`. `Close` waits for every connection's `Send` in progress, and for `Close` of
a given-up client, so a `Send` must return once its connection is gone. A hook may start
transactions of the store; what runs on the store's writer may not. The
goroutine of a group waits for the store's writer and for nothing else, and what runs on the writer
takes no lock of the loop: so no lock of a client, of a host's session or of the node can close a
circle through the loop, as long as that code keeps to this paragraph.

**For the files that build on the loop.** `loop.ask(group, f)` runs `f` on the goroutine of a
group and waits for it; there `runReader(g.state, conn.device)` checks group existence and access,
`runErr(re, code, msg)` builds an error answer, `g.watch(conn, stateOnly)` subscribes a seated
connection, `g.transact` and `g.settle` write and finish a result, `g.deliver` sends items, and
`conn.send(frame)` queues a frame behind the ones before it. Both `Loop.Sync` and `Loop.Fetch`
take a typed request on `(conn, req)` and read their `store.Snapshot` on the goroutine of the
group through `loop.ask`. `runDisk` is the `Disk` of a transaction.

**Diagnostics** ([diagnostics](../../planning/contracts/diagnostics.md), `diag.go`). The loop logs
through `log/slog` with a logger that holds `node`, the first 8 characters of `LoopConfig.Home`;
a line holds ids, counts and states, never the text of a message. `home.attach` and `home.detach`
(`why`: `gave_up` for a connection the loop gave up, `ended` otherwise; once per connection,
`dev` is the device cut to 8 characters); `cmd.reply` (`g`, `dev`, `re`, `t` the key of the
command table, `code` `ok` or the error code) for the answer of every command, written before the
answer is queued and so after the `rows.send` of the same command; `rows.send` (`g`, `seq` the
first and last row, `to` the connections that were sent a frame); `inbox.send` (`g`, `dev`,
`items`) for each connection that is sent items; `ack.recv` (`g`, `dev`, `item`); `bg.start` and
`bg.stop` (`name`: `clock`, `group`, `pump`, `watch`, `webpush`; `g` for `group` and `webpush`)
around every goroutine the loop starts, the stop written before the goroutine's `Done`, so that
`Close` returns after it.

## The task machine

`machine.go` holds the table of [the task machine](../../planning/contracts/task-machine.md) as one
function, `Step(task, event)`: one `proto.TaskRow` and one `Event` in, the row as the event leaves
it and its `Effects` out. It is pure and reads no other row, no `State` and no `Disk`. Every
function that moves a task calls it and adds nothing to its rules.

- **The event.** `Kind` names the row of the table (`OnPause`, `OnReport`, …). `By` is the
  sender as the function has established it from `c.Who`: `ByHost` for the host of the task's
  assignee, `BySecretary`, `ByAdmin`, `ByPerson`, `ByAI` for a working AI and never for the
  secretary, `ByHome` for a timer or for what follows from another task's row. `Member` is the
  member the command is by, its `as` or else the person: the machine itself sees whether it is the
  task's assignee, and writes it into the wait of a manual pause (row 12, `wait.by`).
  `Now` and `Limits` come from the command and the group row. `Pending` is the task's pending
  cards, oldest first: every row that sets or clears a card wait reads it. `Report` is the report
  message of a submission (row 5). `Blocked` and `Busy` are
  what a task that may start needs to know of the other tasks: a dependency is not done, and
  another started task has the folder of its assignee. `Model` and `Effort` are what the
  task keeps of its own when it gets another assignee (row 11).
- **The effects**, in the order to apply them. `Retire` selects queued items of the task to
  withdraw; an empty field selects every value. `Items` are the items to queue. Each is a
  `TaskItem`, which the function completes into an `Item`: the task and the message its
  row names, and the secretary as the AI of a `notice`. `Cards` says what the task's
  pending cards become. `System` is the code of the system message to write, in the main line when
  `Main` is set and in the task's thread otherwise.
- **A refusal** is a `TaskRefusal`; its text is the code of the answer: `conflict`, `paused` or
  `forbidden`. The row comes back unchanged.
- **Other tasks.** One call moves one row. When a row may have freed a dependency or a folder (a
  report submission, a cancel, another assignee) the function sends `OnReleased` to each queued task,
  in the order of `num`, with `Blocked` and `Busy` as the tasks before it left them (`tskRelease`,
  "Task commands" below): the task starts, or its wait says what holds it now. After `OnCancel` it
  sends `OnOrphaned` to each queued task that depends on the cancelled one. For `group resume` it
  sends `OnGroupResume` to every task.
- **Left to the function.** The checks its row makes on a card or on the group; the fields a
  command only copies into the row (`thread.count`, `thread.last`); the bodies of the messages;
  who reassigned, which goes into the `reassigned` cards; for row 23, the timer and telling the
  secretary once per quiet period. The machine sets `stats.started` of a task that starts and
  `stats.ended`.

## Groups and members

`cmd_group.go` holds `group` `create`, `set` and `delete` ([commands](../../planning/contracts/commands.md)
1.1; [rows](../../planning/contracts/rows.md) 1 and 2), under `group/create`, `group/set` and `group/delete`;
`group` `pause` and `resume` belong to `cmd_pause.go` (unit HM-14). `cmd_member.go` holds `member`
`add_ai`, `set` and `remove` ([commands](../../planning/contracts/commands.md) 1.2), under
`member/add_ai`, `member/set` and `member/remove`; `member` `status` belongs to `cmd_hostev.go`
(unit HM-16). Where the contracts are silent, they do this:

- **`group/create`.** Only a person of this node's owner (`c.Who.AI` empty, `c.Who.User ==
  s.Owner`) may create a group, else `forbidden`. A `g` that differs from `n`, or an empty `name` or
  `member_name`, is `bad_request`. A group that already exists (`s.Group.ID` not empty) is answered
  `conflict`. It writes the `group` row (default `limits`,
  `created` `c.Now`) and the owner's `human` `member` row (`role` `owner`, `online` true,
  `last_seen` `c.Now`), and one `device` row per entry of the owner's log, with `GroupsChanged` true. The owner's member id is the first 16 bytes of
  the SHA-256 of `SoloDawn group owner <n>` in base64url, so the function stays pure
  ([issues](../../issues.md)).
- **`group/set`.** By an admin, else `forbidden`. Sending none of `name`, `limits`, `secretary`,
  `secretary_effort` and `repo`, or an empty `name`, is `bad_request`.
  `repo` is where the group's shared repository is ([board](../../planning/contracts/board.md)
  section 10): one line (no line break) of at most 300 characters, else `bad_request`; `""`
  removes it from the row. The home stores it and reads it for one rule, `repoOK`. The row's
  `reqs`, the last requirement number given out, is written by `reqNew` and kept by `set`. `secretary`,
  when sent, must name an AI in `State.AIs` that is not assignee of an open task
  (`queued`, `active`, `paused`, `failed`), else `conflict`; any previous secretary's member row
  loses `secretary`, and the named AI gains it when not already set. `GroupsChanged` is set when
  `name` changes, because `groups` carries each group's name. `secretary_effort` is checked as a
  member's `effort` (at most 32 code points, no control character); `""` removes it from the row.
- **`member/add_ai`.** By a host of a member: `c.Who.AI` must be empty, else `forbidden`; the
  `name` of the latest `add` entry for `c.Who.Device` in `State.Logs[c.Who.User]` becomes
  `host_name`. An empty `name` or `workspace`, a `cli` that is not made of `a` to `z`, `0` to `9`
  and `_`, or an `account` outside `personal`, `team` and `api_key` is `bad_request`. `workspace`
  is stored as sent: the host checked and resolved the path, which may be one of another operating
  system than the home's, so the home judges nothing else about it. `secretary: true` when the group already has a
  secretary requires an admin, else `forbidden`. An `id` or `name` already held by a human or AI
  member of the group is `conflict`. The new `ai` `member` row starts with `state` `dormant`,
  `since` and `last_seen` `c.Now`, `path` `local` when `c.Who.Device == s.Home` and `direct`
  otherwise, `allow` `[]`, `usage` `{}`, and `follow` as sent; when `secretary` is true, any previous secretary loses
  the flag and `group.secretary` becomes `id`.
- **`member/set`.** Handles a person's `role` (`peopleSet`, `cmd_people.go`: only the
  group owner changes another person's `role`, to `admin` or `member`, else `forbidden` or
  `bad_request`; the owner's own row cannot be changed), a person's `acct` (`peopleSetAcct`: only
  that person, not an AI of theirs, else `forbidden`; `provider` `google` or `github`, `handle` at
  most 64 characters, `avatar` empty or a PNG or JPEG data URI of at most 4,096 characters, else
  `bad_request`; both `role` and `acct` is `bad_request`) and AI settings: sending none of `name`,
  `account`, `allow`, `approvers`, `tool`, `follow` and `ProfileSet` (`model`, `effort`, `tier`,
  `skills`), an empty `name`, an unknown `account`, or a non-`true` `follow` is `bad_request`. An
  unknown `id` is `not_found`. For an AI, the rules of [profiles](../../planning/contracts/step-3/profiles.md)
  section 2 apply: the signer must be the AI's owner (`c.Who.AI` empty, `c.Who.User == ai.User`),
  its host (`s.Hosts`) sending `approvers` alone when no profile field or `follow` is set, or its
  host sending `follow` together with all four profile fields and no other field on a row that has
  `follow` (`conflict` when the row has its own profile, `forbidden` for any other host
  profile/`follow` combination). Any edit with `follow` or a profile field writes `follow` from
  the command (setting `true` or clearing it); other edits keep `follow` as it is. A `name` held by
  another member in the group is `conflict`; keeping the AI's own `name` is accepted.
- **`member/remove`.** An unknown `id` is `not_found`. Removes either a human member
  (`peopleMayRemove`, `peopleRemove` in `cmd_people.go:147-167`: an owner is never removed; the
  person themselves or the group owner may remove anyone else, and an admin removes only a person
  whose role is `member`, else `forbidden`; refused with `conflict` while one of the person's AIs
  has an unfinished task) or an AI member (by the AI's owner or an admin, else `forbidden`).
  Removing an AI that is assignee of an open task is `conflict`. Otherwise the member row
  becomes a `gone` marker and any queued inbox items for that AI (`c.Disk.Queued`) are retired in
  `Result.Retire`. Removing the secretary also clears `group.secretary` and writes `system`
  `no_secretary` in the main line with id `n`.

## Briefs

`cmd_confirm.go` gates mention and call delivery by the AI owner's word
([step-2 confirmations](../../planning/contracts/step-2/confirm.md) sections 2–5).
Personal and team accounts require the owner; API-key accounts also accept their allow list.
Task participants receive thread messages without a new card, except a correction (Posts, notes and
forget, below). Otherwise each AI gets a pending `direct` or `ask` card, on the main line and also
in the request's thread. Only its owner may confirm or deny it; a confirmation delivers once. A
denied call becomes `denied` and gives its caller a `reply` carrying the card, plus a secretary notice. Denied direct requests from current
AI members also notify the secretary. Human `post/confirm` requests create `watch` cards; confirming one
queues a host-only `watch` item, outside the wake cap. The confirmation timer expires cards when
the AI, watch requester or retained request disappears. Approval decisions require both the
card's approvers and the AI row's current approvers.

`cmd_confirm_task.go` finishes results with task rows or task items before sealing them;
other commands need no task disk reads. Rows 1 and 11 create missing
role cards, including queued tasks. Cards use the request and AI
as their stable identity. `TaskRow.Asked` names the AIs whose role in that task needs the card:
every role but one the AI's owner gave by `task assign`, or one of a brief that the confirmer's
word was enough for. Such a role has no card there (`cftCard`), so a card of the request neither
holds nor starts it. Pending or denied roles receive no work items. An active assignee waits
on its pending card at every step. Confirmation takes priority over
ordinary card waits. Confirmation releases active role items, while later activations use the same
grant; denial clears its wait and notifies the secretary. Decisions write only changed task
waits, leaving queued and paused task rows untouched. The confirmation timer expires obsolete
role cards. An owner's own reassignment needs no
card. The retention query keeps non-final tasks' requests and direct grants. Participation for
thread messages is inferred from existing task fields, with the historical ambiguities recorded
in `issues.md`; pending/denied role cards never confer participation.

Watch admission checks `body.what`, target ownership and empty `mentions`, not `thread`, `re` or `text`.

`cmd_brief.go` holds `post` of kind `brief` and `act` `confirm` and `revise` on it
([commands](../../planning/contracts/commands.md) 1.3 and 1.4;
[messages](../../planning/contracts/messages.md) 2.1 and 3.1), under the keys `post/brief`,
`act/confirm` and `act/revise`. Where the contracts are silent, it does this:

- **Post.** Only the secretary posts a brief, else `forbidden`; a group without one has nobody who
  can. What the payload says by itself is `bad_request`: a `thread` that is not `null`, no
  criterion, no task, an empty or multi-line `reason` (or one over 200 code points — checked at
  post only, left out of confirm-time `briefStill` so pre-upgrade briefs still confirm), a dependency
  that is not an earlier entry or that is named twice, and a member named twice in `mentions`
  ([commands](../../planning/contracts/commands.md) 1.3, shared with `cmd_post.go`).
  What the group says is `conflict`: a mentioned id or requester who is no member (a person is
  required when opening a new requirement), an assignee who is no working AI (an AI member other
  than the secretary), a `replaces` that names no brief that is `pending` or `revise`, or a
  `replaces` from another requirement.
  Without `body.req`, a brief replacing one of a requirement inherits its `req`; otherwise it opens a
  new requirement at stage `planning` and writes its id into `body.req`. Any `pending` or `revise`
  brief of that requirement is marked `superseded` in the same transaction (whether or not `replaces`
  names it), and the new brief joins `req.cards` on post. The row is a main-line card with `main`
  false, `ts` as signed, `state` `pending`, and a body encoded again from the checked fields; an
  optional `preset` is validated with `presetBriefCheck` (`cmd_brief.go`, `preset.go`). A post
  creates no task and queues no item (A5.2). A superseded brief keeps its state with `status`
  `superseded`.
- **Act.** `confirm` has no `text` (optional `arg` holds task choices), `revise` no `arg` and at most a `text` that is
  not empty and is at most 1,024 bytes as a JSON string, its quotes included; else `bad_request`.
  Then an act names no message: `not_found`; a message that is no brief: `bad_request`; a signer
  that is not a person who is the requester or an admin, which an `as` never is: `forbidden`; a
  brief that is not `pending`: `conflict`. The brief's `state` gets `by` (the person's member id),
  `at` (the home's time) and the signed `act`; a `revise` with a `text` also gets `note`.
- **Confirm.** The checks of the post are made again against the group as it is now, and a brief
  that fails one is answered `conflict` (for example, if the brief it replaces has been superseded
  since the post). Then each entry becomes a task through `Step` with `OnConfirm`,
  `By` `ByPerson` (row 1 takes a person and an admin alike), `Blocked` when the entry has a dependency (a dependency is an
  earlier entry, created by the same confirm, so it is not done), and `Busy` when a started task
  has the folder of its assignee: one the group has, or an earlier entry that this confirm
  started. So of two entries for one AI, or for two AIs that share a folder, the second is queued
  with wait `busy`. The row has `num` from
  `State.Num + 1` in the order of the entries, `origin` `brief`, `brief` the card's id,
  `depends` as task ids, and `created` and `stats.started` the home's time.
  Each task has a `task` message in the main line, with the task's own id.
- **Ids.** The id of the task of entry `i` is the first 16 bytes of the SHA-256 of
  `SoloDawn brief task <n of the act> <i>`, in base64url: a function has no randomness, and
  nobody can know the id before the act arrives. An id that a task or a message already has is
  answered `conflict`.
- **Items.** Each item of row 1 (`assign` for a task that starts) names the task and its task
  message. Then the secretary gets `confirmed`, naming the brief, after a `confirm` and after a
  `revise`; a group without a secretary gets none. A queued task gets its `assign` when it starts
  ("Task commands" below).
- **In a requirement.** A brief may carry `req`, `agreements`, and `after` on its
  tasks. `briefShape` and `briefMembers` call `brief_req.go` for what that means, at the post and
  again at the confirm, and a confirmed brief writes its agreements and joins the requirement's
  `cards` beside its tasks ("The group board" below). A task of the brief is queued when
  `tskHeld` says it waits: a dependency of the brief or a task of `after` that is not done.

## Summaries

`cmd_summary.go` holds `post` of kind `summary`
([commands](../../planning/contracts/commands.md) 1.3;
[messages](../../planning/contracts/messages.md) 2.5), under the key `post/summary`: by the
secretary, in the thread of a `done` task, else `conflict`. The home fills the body from the task
row: `minutes` from `stats.started` to `stats.ended`.
With `req` in its body and no thread it is the summary of a requirement, whatever its stage, in
the main line alone (`not_found` for a requirement the group does not have): the home fills
`num`, `title`, how many of its tasks are `done`, the wake-ups it cost and the whole minutes
since it was created.

## Task commands

`cmd_task.go` holds `task` `start`, `assign`, `pause`, `resume`, `cancel`, `fail` and
`preempted` ([commands](../../planning/contracts/commands.md) 1.5;
[task-machine](../../planning/contracts/task-machine.md) rows 2 and 10 to 16), under the keys
`task/start`, `task/assign`, `task/pause`, `task/resume`, `task/cancel`, `task/fail`
and `task/preempted`, and the rule that one folder takes one task at a time (section 2 of the task
machine). Reports live in `cmd_report.go`, and `task add` in `cmd_taskadd.go`
("The group board" below). Where the contracts are silent, it does this:

- **Start.** Only a working AI starts a task, else `forbidden`. An `origin` other than `direct`
  is `bad_request`. An `id` already held by a task or a message is `conflict`. The row
  gets `num` `State.Num + 1`, `depends` `[]`,
  and `created` and `stats.started` the home's time; its `task` message in the main line has the
  task's own `id`. The answer carries `num`, and nothing else: a host learns from the task row
  whether the task is `active` or `queued` behind another one.
- **The folder.** The folder of a task is the pair `host` and `workspace` of its assignee's member
  row (`tskFolder`). `tskBusy` says whether a started task (`active`, `paused` or `failed`) other
  than the one asked about has the folder of an AI; two AIs with one path on one host share it,
  and one path on two hosts is two folders. Rows 1 and 2 read it for the task they create, and
  row 11 for the assignee it is to set.
- **Starting queued tasks.** `tskRelease` runs after every row that may let a queued task start: a
  report (`cmd_report.go`), a cancel and every `task assign`. It takes the group's tasks as
  the result leaves them, goes through the queued ones in the order of `num` and steps each with
  `OnReleased`, `Blocked` and `Busy` judged against the tasks as the ones before it left them. So
  a task it starts holds its folder against the ones after it, and of two tasks behind one folder
  one starts. A row that changed (a task that started, or whose wait went from `depends` to
  `busy`) is put into the result, in place of the row a `task assign` wrote for the same task; a
  task that started gets `assign` with its `task` message as `msg`. A dependency that is not among
  the tasks in memory counts as not done: that is one whose row retention removed before a
  restart, while the task that depends on it was still queued.
- **Sender.** For an existing task, `s.Secretary` maps to `BySecretary`, any other `as` to `ByAI`,
  `s.Hosts` for the task's assignee to `ByHost`, `s.Admin` to `ByAdmin`, and anything else to
  `ByPerson`. Checking `s.Hosts` before `s.Admin` gives the assignee's host row 13b on `task resume`
  and the host rules on `pause`, `assign` and `cancel`.
- **Assign.** `assignee` must be sent (`bad_request` otherwise). After `Step` checks the
  sender, the state, and that a started task does not go to an assignee
  whose folder is busy with another task (`conflict`), `assignee` must name a working AI of
  the group, else `conflict`. When the assignee changes, the task keeps of its `model` and
  `effort` what the new one offers (`offersKept`, "What the assignee offers" below).
  On a `queued` or `paused` task `Step` queues no work item. Then the queued tasks are looked
  at: giving a started task to an AI in another folder starts the task that was queued behind it,
  and a queued task that got another assignee starts when its new folder is free.
- **A person's change is told.** `told` in the machine queues a `notice` for the secretary when an
  admin sends row 11 with another assignee (`reassigned`), row 12 (`paused`), row 13 (`resumed`)
  or row 15 (`cancelled`); the secretary's own commands and a host's queue none. `tskItems` gives
  pause, resume and cancel the group's secretary for it; the cancel's notice comes before the
  `dependency_cancelled` notices of the tasks that depended on it.
- **Cards and queue.** Every step over an existing task passes the task's pending `approval` and
  `decision` cards from `c.Disk.Pending()`, oldest first. `Retire` withdraws matching items of that
  task from `c.Disk.Queued()`. `Cards` `reassigned` updates the
  task's pending `approval` cards, whose state gets `at` and `by`, the member id of the sender of
  the `task assign`; `expired` updates its pending `approval` and `decision` cards, with `at`
  alone.
- **Pause.** The `manual` wait of row 12 gets `by`, the member id of the sender: the secretary's,
  or the person's.
- **Cancel.** By the secretary or an admin; a host cancels nothing. After `OnCancel`, each `queued`
  task whose `depends` names the cancelled task is stepped with `OnOrphaned`, in sorted task id
  order, queuing `dependency_cancelled` notices when the group has a secretary. Then the queued
  tasks are looked at: the first one behind the cancelled task's folder starts.
- **System messages.** `task fail` refuses a `reason` other than `crash` or `timeout` with
  `bad_request`. At `limits.failures` (row 14) it writes `system` `task_failed` under id `n` in the
  task's thread (or answers `conflict` if `n` is taken), mentioning the brief's requester when still
  a member and the assignee's owner without duplicates, and sets the `task_failed` notice's `msg` to
  that message. `task preempted` reads the jump message `msg` (`not_found` if absent) and writes
  `system` `preempted` under id `n` in the task's thread. A `task assign` that changes the
  assignee writes `system` `reassigned` under id `n` in the task's thread (or answers `conflict`
  if `n` is taken), with `by` the member id of the sender and `from` and `to` the AIs
  (`tskAssigned`); an admin's notice of it names that message. These thread messages advance
  `task.thread.count` and `task.thread.last`. A group without a secretary queues no `notice`.
- **Requirements.** `task assign` also answers `conflict` when the unfinished tasks of the task's
  requirement, with the assignee it sets, would work on more than one computer in a group without a
  `repo` (`repoOK`); a task without a requirement is not checked. `tskRelease` judges a queued task
  with `tskHeld` and gives a newly started task its task message as `msg`.

## Posts, notes and forget

`cmd_post.go` holds `post` of kinds `text`, `progress`, `question` and `handback`
([commands](../../planning/contracts/commands.md) 1.3;
[messages](../../planning/contracts/messages.md) 1 and 2.10;
[rows](../../planning/contracts/rows.md) sections 4 and 5), under `post/<kind>`. `cmd_note.go`
holds `note`, `note_edit` and `forget` ([commands](../../planning/contracts/commands.md) 1.6;
[rows](../../planning/contracts/rows.md) sections 5 and 6). Where the contracts are silent, they do
this:

- **Who and placement.** `text` is by a person or an AI; `progress`, `question` and
  `handback` are by an AI, else `forbidden`. `progress` belongs in a thread (`thread`
  not `null`), else `bad_request`; `handback` is in the thread of the AI's task, or in the main
  line for a session without one, which the home cannot tell apart and so takes either. None of
  the four is
  raised from a thread, and the row is written with `main` `false`. The body of each is `{}`:
  whatever a `post` carries there is not read, and the row's `body` is `{}`. A correction is the
  exception.
- **Correction.** A `text` with `body.at` (`postAt`) is a person's correction of the one AI it
  mentions ([commands](../../planning/contracts/commands.md) 1.3). `postCorrection` keeps `at` on
  the row, sets `main`, and gives its item `Item.Jump`. `cfmAllowed` asks the AI's owner for it also
  in the thread of the AI's own task, where a remark needs no card, and `cfmConfirmedItems` queues
  the item of a confirmed one as a jump too. The home does not look up the step `at.n`, and takes a
  `thread` that names a finished task as for any post.
- **Thread and mentions.** A non-null `thread` must name a task in `State.Tasks`, else `not_found`.
  `(*State).postMentions`,
  shared with `cmd_brief.go`, checks the `mentions` rule of
  [commands](../../planning/contracts/commands.md) 1.3. `re` is kept as signed without looking up
  the answered message, which retention or `forget` may have removed.
- **Rows and items.** Every command that creates a `MsgRow` under `c.Nonce` checks `tskNonceFree(c)`
  (`conflict` when `Disk.Msg` already holds that id) so a duplicate nonce never overwrites an
  existing message row. Every post writes its `MsgRow` with `ts` as signed and `body` encoded without
  HTML escaping; a post in a thread follows it with the updated `TaskRow` (`thread.count` + 1, and
  `thread.last` with `text` cut to at most 200 UTF-8 characters). A post never queues an item for
  its own author ([commands](../../planning/contracts/commands.md) 1.3): `text`, `progress` and
  `question` queue `mention` for each other mentioned AI in `mentions` order, a main-line `text`
  from a person that mentions no AI queues `mention` for `Group.Secretary` when set, and a
  `handback` posted in a thread queues `notice` (`code: "handback"`) for `Group.Secretary` when
  set.
- **`note` and `forget`.** `note` is by a person or an AI; a non-null `task` that names no task in
  `State.Tasks` is `not_found`, and the `NoteRow` gets `ts` as signed (`c.Timestamp`). For a
  context note (`type` empty) whose `text` a live context note (`Disk.TypedNotes("")`) already has,
  `notePut` writes nothing and answers `ok`; otherwise if `Disk.Note(p.ID)` already exists, `notePut`
  refuses with `conflict`. When `type` is set (`preset` or `kb`), `notePut` calls
  `presetNotePut` (`cmd_note.go`, `preset.go`, `kb.go`) to check `name` and replace an existing
  live note of that `(type, name)`. `forget` is by an admin only (`forbidden`); `r` must be `note`
  (`bad_request` otherwise); a missing or already forgotten row is `not_found`;
  otherwise a `GoneRow` (`gone: true`) replaces it.
- **`note_edit`.** By a person only: one signed for an AI is `forbidden` before the payload is
  read. It reads the live note through `Disk.Note`, so a forgotten one is `not_found`, and
  `noteRename` checks the name: none on a context note, on a typed note one of
  `presetNameOK` that `Disk.TypedNotes` gives to no other note of that type (`conflict`). The
  `NoteRow` keeps its `pos`, `task` and `type`, and takes `name`, `text`, `by` and `ts`.

## Cards

`cmd_card.go` holds `post` of kinds `approval` and `decision`, and `act` `approve`, `deny` and
`choose` on them ([commands](../../planning/contracts/commands.md) 1.3 and 1.4;
[messages](../../planning/contracts/messages.md) 2.3, 2.4, 3.2 and 3.3;
[task machine](../../planning/contracts/task-machine.md) rows 17 to 20), under `post/approval`,
`post/decision`, `act/approve`, `act/deny` and `act/choose`. It reads a task's pending cards with
HM-9's `tskPending`, and checks mentions with HM-6's `postMentions`. Where the contracts are silent:

- **Post.** Both card kinds may be posted in the main line (`thread` `null`, with `body.task` `""`
  for `approval` and omitted for `decision`) or in a task's thread (`thread` equal to `body.task`).
  Duplicate mentions are `bad_request`; mentioning a non-member is `conflict`. For a card on a
  task, a missing task is `not_found`, and `Step` (`OnApproval` or `OnDecision`, with
  `BySecretary` for the secretary and `ByAI` for any other AI) runs before the duplicate-id check,
  so `forbidden` and `paused` precede `conflict` on a taken `n`. A card in a thread advances
  `task.Thread` (`count` + 1, `last.text` cut at 200 runes) and writes `[card, task]`.
- **Act.** Empty `arg` or `text` strings are rejected as `bad_request` like unknown fields; a
  missing message is `not_found`, and an action on the wrong message kind is `bad_request`. Cards
  naming a task run `Step` (`OnApprove` or `OnChoose`) with `ByPerson`, writing `[card, task]`
  only when `Step` changed the task row and `[card]` otherwise. Main-line cards update the card row
  and queue `decided` for the asking AI directly. `decided` items are queued only for AIs still in
  `State.AIs`.

**The secretary's first word** (`card_asked.go`; [messages](../../planning/contracts/messages.md)
2.4 and 3.3; [commands](../../planning/contracts/commands.md) 1.4; [task
machine](../../planning/contracts/task-machine.md) rows 19a to 19c and 24). Its names start with
`card`, as `cmd_card.go`'s do; its acceptance steps are `homeSec…` in
`features/home_secretary_test.go`.

- **Asked.** A decision card starts `asked`, not `pending`, when the group has a secretary, the
  poster is not the secretary, the secretary is neither `offline` nor `limited`, and its owner may
  choose the card (`cardOwnerMay`: the owner is in `body.to` or is an admin). The home clears
  `opinion` and `settled` of a posted body, queues the secretary a `notice` `decision_asked` and
  no reminder or Web Push, and a task waits with `wait.kind` `secretary` (`OnDecision` with the card
  kind `secretary`).
- **`act settle` and `act refer`**, by the secretary only (`forbidden`), on an `asked` card
  (`conflict` otherwise), with a `text` of 1 to 512 bytes as JSON text, the opinion.
  `settle` re-checks `cardOwnerMay` when it arrives (`forbidden`) and needs an `arg` that is one
  of the card's options (`bad_request`); the card is `decided` by the secretary, with `opinion`
  and `settled` true, and its task steps with `OnSettle`. `refer` has no `arg` (`bad_request`); the
  card becomes `pending` with the opinion, its task steps with `OnRefer`, and the people get the
  reminder. Neither rewrites a signed field; `recommended` stays as signed.
- **The hand-on.** The timer `asked` hands every `asked` card whose row was written at least 5
  minutes before on the home's clock (`mt`, read by `Disk.Asked`) to the people as `refer` does
  without an opinion (`OnHandOn` by the home), never while the group is paused; `group/resume`
  hands on the overdue ones in its own transaction. A person may `choose` an `asked` card as a
  `pending` one. The finisher `asked` retires the secretary's notice of each card that a result
  takes out of `asked`, and a task's end expires its `asked` cards as its `pending` ones.

## Device-log events

`ev_device.go` registers `Events["device"]`, which receives a `[]proto.DeviceRow` slice accepted by
the node for one person ([envelope](../../planning/contracts/envelope.md), section 4;
[rows](../../planning/contracts/rows.md), section 2). It accepts `State.Owner` and any human
member of the group (`user != s.Owner && s.human(user) == ""`, `ev_device.go:17`), ignoring other users,
clones `State.Logs[user]` (`identity.Replay`) and applies each entry whose `ver` exceeds the held log,
skipping any `add` entry for a device already valid in another person's log (`State.deviceTaken`) and
emitting only entries accepted by the replayed log. It sets `Result.GroupsChanged` when an `Online`
device's access (`State.Serves`) changes between served and unserved.

## Submissions

`cmd_report.go` holds `post` of kind `report`
([commands](../../planning/contracts/commands.md) 1.3;
[messages](../../planning/contracts/messages.md) 2.7 and 2.11;
[task-machine](../../planning/contracts/task-machine.md) row 5), under the key `post/report`.
Where the contracts are silent, it does this:

- **A report ends the task.** `post/report` is by an AI (`forbidden`), in a thread
  (`bad_request`) of a task (`not_found`), with the `mentions` rule of every post. Then row 5
  judges it: `forbidden` unless `as` is the task's assignee, and `conflict` for a task that is not
  `active` or `paused`. On acceptance it writes, in this order: the `report` message (whose id `n`
  becomes the task's `report`); the `system` message `task_done` in the task's thread; the task
  row, `done`, with `stats.ended`; the task's pending cards, `expired`; and the rows of the queued
  tasks that start now or wait for something else now (`tskRelease`). The secretary's `notice`
  (`task_done`) names the `system` message; each task that started gets `assign`. A refused report
  writes no row.
- **Derived ids.** `n` names the `report` row, so the `system` row `task_done` gets the first
  16 bytes of the SHA-256 of `SoloDawn task_done <n>` in base64url ([issues](../../issues.md)).
- **Where the work is.** The body of a report may carry `branch` (one line) and `commit` (7 to 40
  hexadecimal characters), else `bad_request`; row 5 writes both into the task row. When the group
  has a `repo`, a report without both is `bad_request` too, a rule that is checked after the task
  machine has judged the sender and the task, and the report of a task of General is no exception
  ([board](../../planning/contracts/board.md) section 10). Nothing else is checked of either.
- **Rounds.** `post/report` is a post, so `rounds.go` wraps it: a round is counted on the task of
  the post's thread, whichever other task rows the result holds.

## Host events

`cmd_hostev.go` holds `member` `status` and the `HostOfflineEvent` (`"host.offline"`) handler
([commands](../../planning/contracts/commands.md) 1.2 and 1.9;
[messages](../../planning/contracts/messages.md) 2.11;
[rows](../../planning/contracts/rows.md) 2 and 4;
[task-machine](../../planning/contracts/task-machine.md) 5), under `Commands` key `member/status`
and `Events` key `HostOfflineEvent`. Where the contracts are silent, it does this:

- **Payload and target.** When `event` is present, `code` must be one of the host codes
  (`turn_interrupted`, `rate_limited`, `login_invalid`, `session_replaced`; `cap_reached` is postponed
  with `settings.set`), else `bad_request`; an omitted or `""`
  `detail` is left out of the row body, and a non-empty `event.task` must exist in `State.Tasks`,
  else `not_found`. An `id` not in `State.AIs` is `not_found`; any signer for which
  `State.Hosts(c.Who, id)` is false (another device, or a command carrying `as`) is `forbidden`.
- **Offers.** `offers`, when sent, replaces the row's (`[]` removes it) and is checked against the
  table of rows.md section 2 only: at most 24 entries, a `name` of at most 100 code points and at
  most 8 `efforts` each (`hevOffersFit`), else `bad_request`. What the secretary names for a task is
  compared with it ("What the assignee offers" below).
- **Rows and notices.** The AI's `AIMemberRow` gets `State`, `Task`, `Path`, `Usage` and
  `LastSeen = c.Now`; `Since` becomes `c.Now` when `State` changes and stays as it was when `State`
  is unchanged. When `event` is present, the home writes a `system` `MsgRow` (`id` `n`, `by`
  `"system"`, `ts` `c.Now`, `mentions` `[]`, or the AI's owner for `login_invalid`, and `ai` set to `id`) in the thread of `event.task`
  when set, advancing `task.Thread.Count` and `task.Thread.Last` (`text` `""`, `ts` `c.Now`) on the
  task row, or in the main line otherwise. For `login_invalid` and `rate_limited`, when `State.Group.Secretary` is not
  empty, it queues `Item{AI: s.Group.Secretary, Why: "notice", Msg: n, Code: code}`.
- **Closed host connection.** When `Loop.Detach` ends a connection that took inbox items
  (`Conn.taker`, set by `Loop.Inbox`) and no other taker connection of `device` remains on the
  loop, `Loop` fires `HostOfflineEvent` with `device`. For every AI in `State.AIs` in id order with
  `Host == device` and `State != "offline"`, the handler sets `State = "offline"`, `Task = ""` and
  `Since = now`, leaving `LastSeen`, `Path` and `Usage` unchanged.

## Sync

`sync.go` answers `sync` requests on `Loop.Sync(conn, req)` with a typed `proto.Sync`
([datachannel](../../planning/contracts/datachannel.md) section 4;
[sync](../../planning/flows/sync.md) sections A, C and E).

- **Checks.** A group that has no goroutine or whose `group` row does not exist is answered
  `not_found`; a connection whose device `State.Serves` refuses is answered `forbidden`
  (`runReader`); a connection that has already detached receives nothing.
- **The cut.** Like `Loop.Fetch`, `Loop.Sync` runs its read on the goroutine of the group through
  `loop.ask`. There it opens a `store.Snapshot`, reads at `S = snap.Seq`, closes the snapshot,
  queues `reset` (when resetting), `rows` batched to 61,376 bytes by `runBatches` (no frame when
  there are zero rows) and `synced {re, ok: true, g, seq: S}`, and then calls
  `g.watch(conn, req.StateOnly)` before returning. Every change committed after `S` runs as a later
  job of the group's goroutine, so its `rows` push is queued strictly after `synced` and is neither
  missing nor sent twice. Any store error (`Snapshot`, `DeltaCount`, delta or cold read) is passed
  to `LoopConfig.Report` and answered `internal` without subscribing the connection.
- **Delta or reset.** Where the contract does not state what happens when `since > S` (for example
  a client cursor from before a store rebuild), `sync` resets so stale higher-numbered rows are
  dropped. A delta is sent when `0 < since <= S`, `since >= purged` and `DeltaCount(since, S) <= 1000`:
  all rows in `(since, S]` in increasing `seq` order, `gone` markers included, or with
  `state_only` the state rows of that range with their markers (`store.Snapshot.StateAfter`): the
  `group`, `member`, `device`, `task` and `req` rows and the `board` rows whose requirement is
  not archived at `S`, so an entry written before its requirement was archived is not in a later
  read. A full reader's delta holds every row, `rev` rows and such entries included
  ([board](../../planning/contracts/board.md) 2.6). Otherwise `sync` first queues `reset` (including for
  `since <= 0`), then for `state_only` sends `StateRows`, and for a full reader merges `StateRows`,
  `Pending` (the `pending` and `asked` cards) and the newest 50 main-line messages (`PageThread(nil, 0, 50)`) without duplicates in
  increasing `seq` order. Neither holds a `rev` row or an entry of an archived requirement.

## Group pause and resume

`cmd_pause.go` holds `group` `pause` and `resume`
([commands](../../planning/contracts/commands.md) 1.1;
[messages](../../planning/contracts/messages.md) 2.11;
[the task machine](../../planning/contracts/task-machine.md) row 24), under the keys `group/pause`
and `group/resume`:

- **Who.** Both require `s.Admin(c.Who)` (`forbidden` for a non-admin person or any command carrying
  `as`); they carry no fields beyond the group command header checked by the seam.
- **Idempotence.** Pausing a group whose `group.paused` is already set, or resuming one whose
  `group.paused` is `null`, returns `ok` without writing rows or queuing items.
- **Rows.** Otherwise `group/pause` sets `group.paused` to `{"by": c.Who.Human, "at": c.Now}` and
  writes main-line `system` message `group_paused` (`id` `n`, `ts` `c.Now`, `by` `c.Who.Human`)
  through `tskThreadSystem`. `group/resume` clears `group.paused` to `null` and writes main-line
  `system` message `group_resumed` with the same fields.
- **Waking tasks.** On `group/resume` of a paused group, `Step` runs with `OnGroupResume` (`ByHome`)
  over `State.Tasks` in sorted task-id order and completes items through `tskItemCtx`: `resume` goes
  to each `active` task with `wait` `null`.

## Rounds, jumps and quiet tasks

`rounds.go` holds the `jump` command ([commands](../../planning/contracts/commands.md) 1.4, R-72),
the `quiet` timer and its `After` hook ([task-machine](../../planning/contracts/task-machine.md)
row 23), and the thread round transitions (rows 21 and 22, and section 4 "Held by the round limit";
[messages](../../planning/contracts/messages.md) 2.11). The `board` commands step the same rows
(`board_wake.go`, "The group board" below):

- **`jump`.** Registered under `jump`. Refuses an AI signer (a non-empty `c.Who.AI`) with
  `forbidden`, a missing `msg` with `not_found`, and any `msg` whose `by` differs from `c.Who.Human`
  with `forbidden`.
  Every unacknowledged `mention` item of `c.Disk.Queued()` whose `msg` is that message jumps
  (`Result.Jump`); `conflict` when none exists.
- **`quiet` timer.** Registered under `Timers["quiet"]` and `After["quiet"]`. When the group has a
  secretary, is not paused and has `limits.idle_notice_minutes > 0`, checks each task in sorted id
  order: if the task has had no activity for at least `limits.idle_notice_minutes`
  (`State.activity`: the later of `thread.last.ts`, else `stats.started` when non-zero, else
  `created`, and of what the task's assignee wrote on the board for it), has not already notified
  the secretary at that last-activity timestamp, and passes `Step` with `OnQuiet` (`ByHome`:
  `active`, `wait` `null`), it queues one `notice` (`code: "quiet"`) for
  `group.secretary`. `After["quiet"]` records the task's last-activity timestamp in the group's
  `State` (in memory) once the transaction commits, so any new thread message starts a new quiet
  period ([issues](../../issues.md)).
- **Rounds.** `Table.Add` wraps every `post/*` entry (`rndWrap`), without depending on file
  initialisation order. On a thread `post` by an AI that mentions another AI (in `mentions` with
  `id` other than `msg.By`, or via a queued `mention` item such as `call`), steps `OnMention` (row
  21); when the round limit pauses the task, writes the main-line `system` message `rounds_limit`
  (`tskThreadSystem`) under `revDerivedID("SoloDawn rounds limit ", c.Nonce)`
  ([issues](../../issues.md)) and queues `notice` (`code: "rounds_limit"`) naming it for the
  secretary when the group has one. Thread `mention` items are queued at once with the updated
  `paused` task row; the host holds them while the task is `paused` or `failed` and delivers them
  again once a person's thread `post/text` (row 22, passing `tskPending`) or an admin's
  `task/resume` (row 13) activates the task.

## Calls

`cmd_call.go` holds `post` of kinds `call` and `reply`
([commands](../../planning/contracts/commands.md) 1.3;
[messages](../../planning/contracts/messages.md) 1, 2.6 and 3.4;
[ask](../../planning/flows/ask.md)), under the keys `post/call` and `post/reply`, sharing
`postCheck`, `postRows` and `postTaskID` with `cmd_post.go` and `cardItems` with `cmd_card.go`.
Where the contracts are silent, it does this:

- **Call.** A self-call (`body.to` equal to `as`) is `bad_request`, a non-null `thread` absent from
  `State.Tasks` is `not_found`, a `body.to` absent from `State.AIs` is `conflict`, and `body.depth`
  above `Group.Limits.AskDepth` is `limit` (A6.4). One `mention` item is queued for `body.to`, with
  `task` set when in a thread, even when `mentions` also names `body.to` or other AIs. In a thread
  the call counts a round through that item, and a reply counts one when it mentions another AI
  (`rndWrap`, see "Rounds"; [ask](../../planning/flows/ask.md) A.3 and D).
- **Reply.** A `re` `null` or a `thread` that differs from the call's `thread` is `bad_request`; a
  missing `re` message on `Disk` or a deleted task in `State.Tasks` is `not_found`. Elapsed `ms` on
  the answered call is `max(0, c.Timestamp - call.Timestamp)` so inter-host clock skew never
  produces a negative duration, followed by the reply `MsgRow` and, in a thread, the updated
  `TaskRow`. When `call.By` is still in `State.AIs`, one `reply` item is queued for it (A6.3).

## The group board

The board of a group ([board](../../planning/contracts/board.md)) is built on one seam, which this
section describes first; the files that use it follow ("The files of the board" below). Rows:
`req` is a requirement (a section of the board), `board` a written entry as it stands, `rev` one
stored version of an entry. `req` and `board` are state rows; `rev` is read from the store.

**What the seam does by itself** (`home.go`, `board_rows.go`, `req.go`, `req_stage.go`, and the
files of the loop):

- `State.Reqs` and `State.Board` hold the requirements by id (General under the group's id, once
  its row is written) and the written entries of every requirement that is not archived, by entry
  id. `Commit` holds a `req` and a `board` row of a result, and drops the entries of a requirement
  whose row arrives with the stage `archived`: archiving rewrites no entry, and `fetch` reads
  them from the store.
- The keys `board/<op>` and `req/<op>`; `Item.Req` and `Item.Entry`, which `inboxSeal` stores; the
  state rows in a load, a push and a read; `fetch` of kind `board` and `rev`; `repo` in `group
  set`; retention ("Retention" below).
- **Finishers.** A `Finisher` is `func(s *State, c *Command, d Disk, now int64, res Result)
  Result`: pure as a `Func` is, it gets the state as it was before the result and returns the
  result with what it adds. `c` is the command, and nil for a timer and an event; `d` and `now`
  are those of the result's transaction. A file registers one with `Finishers.Add(name, f)` in its
  `init`. The names are fixed and so is their order, `board`, `meeting`, `stage`, `cost`: the
  wake-ups of the board, the meeting, the stage of a requirement, and last the cost, which counts
  the items the others queued. A name nobody registered is passed over, and a function under any
  other name never runs. They run on every result before `Seal`: for a command after `cftFinish`,
  which is unchanged and still runs for commands only, and not for a refusal; for a timer and an
  event in `runGroup.rule`, also on a result that holds nothing. So a finisher returns such a
  result as it is, and is cheap on it.
- **The stage** (`req_stage.go`, the finisher `stage`). For each requirement that a task row of a
  result belongs to, the stage is `working` when any task is not final and `ready` when all tasks
  are final, judged by the tasks as the result leaves them (`reqStage`). A changed stage is
  written into the requirement's row, in place of a row of it that the result already has. From
  `working` to `ready` the secretary gets `notice` `req_ready` with `req`. An archived requirement
  keeps its stage. `offered` and `meeting` are written with the meeting card (`cmd_meeting.go`).

**What the files after it call.** These names are the seam's contract with the files below.

| Name | What it is |
| --- | --- |
| `State.Reqs`, `State.Board` | the requirements and the entries, as above |
| `Finishers.Add(name, f)` | registers the finisher `board`, `meeting` or `cost` (`stage` is taken) |
| `stateAfter(s, rows) *State` | the state as the rows of a result leave its `Tasks`, `Reqs` and `Board`, an archive included; everything else in it is the state's own, to read only. A finisher judges on it: `stateAfter(s, res.Rows).settled(ref)` |
| `reqsAfter(s, rows)`, `boardAfter(s, rows)` | the two maps of that view by themselves, as `tskAfter(s.Tasks, rows)` is for tasks |
| `reqNew(s, c, title, requester, card) (proto.ReqRow, proto.GroupRow)` | the two rows that create a requirement: its row (id from the command's nonce, the next number, stage `offered`, `cards` with the meeting card, `cap` 200) and the group row with `reqs` raised |
| `reqGeneral(s, now) proto.ReqRow` | the row of General, written with the first entry that needs it: when `s.Reqs` has none under `s.ID` |
| `reqOf(task) string` | the section a task belongs to: its `req`, or the group's id for General |
| `reqLabel(req) string` | `REQ-3` |
| `reqPut(res *Result, req)` | puts a requirement row into a result, in place of the one it has |
| `s.reqNotice(Item{Code, Req, …}) []Item` | the notice of a case about a requirement for the secretary, none in a group without one. The caller gives `Code`, `Req` and, where the case has them, `Entry`, `Task` and `Msg` |
| `boardNew(entry, by, at) (proto.BoardRow, proto.RevRow)` | the two rows of a new entry: the caller gives what it says (`ID`, `Group`, `Req`, `Kind`, `Status`, `Text`, `Refs` and `To` as lists that are not nil, `OK`, and the optional fields); it comes back as version 1 by that member at that time, with that version's row |
| `boardNext(entry, by, at)` | the two rows of a change: the entry as the caller changed it comes back as its next version, by that member or `boardSystem` |
| `boardClose(entry, why, at)` | the two rows of the version in which the home closes an entry: `closed`, no `wait`, `why` one of `boardAnswered`, `boardUnblocked`, `boardReleased`, written by `boardSystem` |
| `s.settled(ref) bool` | a task that is `done` or `cancelled`; an entry that is `closed`, that is a decision, or that the state does not hold |
| `s.takesPart(d, req, ai) bool` | the secretary; or an AI that takes part (`cfmInTask`: its role started, and no card of that role holds its work back) in a task of that requirement that is not final. `req` is the group's id for General |
| `s.repoOK(tasks, req, ais…) *Refusal` | nil, or the `conflict` of [board](../../planning/contracts/board.md) section 10 with its sentence: the assignees of the requirement's tasks that are not final (`tasks`, as the command leaves the ones that exist) and `ais` (those of the tasks it adds) are on more than one `host` and the group has no `repo`. Nil for `req` `""` |
| `s.activity(task) int64` | when a task was last active: the later of its last thread message and of what its assignee wrote of the entries whose `task` it is |
| `s.cfmMeetCards(c, meeting, attendees) []Row` | what `act start` writes for a meeting: a `direct` confirm card, with the meeting card as its request, for each working AI whose owner's word the starter does not have |
| `s.cfmMeetAllowed(d, meeting, ai) bool` | whether an AI gets its turn: the secretary always; a working AI when `meeting.State` and `meeting.State.By` are non-nil and the starter's word is enough for it, or its card of `cfmMeetCards` is `confirmed` (nil-safe when `State` or `State.By` is nil) |
| `boardWhy`, `boardMeetWhy` | the two values of `why` of an item of the board, `board` and `meet`: defined here once, for the files that queue such an item (`board_wake.go`, `cmd_meeting.go`) and the one that counts them (`req_cost.go`) |
| `State.stale` | by entry id, the version of an open blocked entry or question whose `board_stale` the secretary was told: the memory of the timer `board_stale` (`board_timers.go`), which reads it and whose `After` hook writes it once the notice is committed, as `rounds.go` keeps `quiet`. The seam only makes the map |
| the constants | the stages `reqOffered` to `reqArchived` and `reqOpen`; the kinds `boardClaim` to `boardDecision`; the statuses `boardOpen`, `boardWaiting`, `boardClosed`, `boardVetoed`; `reqCap` |

`settled`, `takesPart` and `activity` read the `Tasks` and `Board` of the state they are called
on: on `s` they judge the group before the result, on `stateAfter(s, res.Rows)` as the result
leaves it. `activity` reads the entry rows, which hold the first and the current version of an
entry: a version of the assignee between the two is in the store only and is not counted.

**The meeting's part of the confirm gate** (`cmd_confirm.go`;
[confirm](../../planning/contracts/step-2/confirm.md) sections 1 and 4). The request of a `direct`
card may be a meeting card. Confirming such a card queues nothing: the attendee joins at its next
turn. The card is dead, and the timer `confirm` expires it, once its meeting card has the status
`ended`.

**The files of the board.** Each file has a prefix of its own for every name it declares: its
functions, types, constants and variables, the helpers of its test file, and its test functions
(`Test` and the prefix with a capital). The seam's names (`req…`, `board…` and the ones of the
table above) are called and never added to. A file that already existed keeps the prefix it has. A
step file under `features/` takes its names from the last column, and registers its steps under
its file's name; `homeBoard…` and the step set `home_board_fixture` are the fixture's.

| File | Prefix | Tests | Feature steps | Holds |
| --- | --- | --- | --- | --- |
| `cmd_board.go` | `bput` | `TestBput…` | `homeBput…` (`features/home_board_test.go`) | `board put`, `ok` and `veto` |
| `board_wake.go` | `bwake` | `TestBwake…` | the same file | the finisher `board` |
| `brief_req.go` | `breq` | `TestBreq…` | `homeBrief…`, as `features/home_brief_test.go` has | what a brief says of its requirement; `cmd_brief.go` keeps `brief` |
| `cmd_taskadd.go` | `tadd` | `TestTadd…` | `homeTadd…` (`features/home_req_test.go`) | `task add` |
| `offers.go` | `offers` | `TestOffers…` | in the steps of a brief, of `task add` and of `task assign` | what the assignee of a task offers |
| `cmd_meeting.go`, `meeting_timer.go` | `meet` | `TestMeet…` | `homeMeet…` (`features/home_meeting_test.go`) | the design meeting, its finisher and its timer |
| `board_timers.go` | `btimer` | `TestBtimer…` | `homeBtimer…` (`features/home_board_timers_test.go`) | the timers `claims` and `board_stale` |
| `req_cost.go` | `rcost` | `TestRcost…` | `homeRcost…` (`features/home_req_cost_test.go`) | the finisher `cost` |
| `cmd_req.go` | `rcmd` | `TestRcmd…` | the same file | `req set` and `req archive` |

What the other files of the package do for a requirement (`cmd_report.go`, `cmd_summary.go`,
`cmd_task.go`, `machine.go`, `rounds.go`) keeps their own prefixes and is told with them
("Submissions", "Summaries", "Task commands" and "Rounds, jumps and quiet tasks"
above).

**Entries** (`cmd_board.go`). Each of the three commands writes the entry as it stands and the
version it makes, two rows (`boardNew`, `boardNext`); what follows from a write is the finisher
`board`. The limits are those of [board](../../planning/contracts/board.md) section 13: a text of
600 bytes, 1,200 for an agreement or a decision, at most 6 lines, 8 members in `refs` and in the
AIs named, 200 bytes for what a claim claims, 300 for the reason of a veto, and 200 entries not
closed and 1,000 in all for a requirement.

- **`board put`** makes a new entry under an id no entry has, else a new version of the entry with
  that id. A new entry is checked in this order, the first failure being the answer: the form
  (kind, status `open`, text, lists without a member twice), the section (General, or a
  requirement that is not archived), what each kind needs (a blocked entry names what it waits for
  in `refs`; only a question, an agreement or a decision names AIs; a claim, and no other kind,
  says `what`, one line), that `refs` names entries or tasks of the group and the AIs named are
  members, that the `task` of an entry is one its writer works on, that every AI named
  takes part in the requirement (`takesPart`, else the refusal says to use `ask`), the room of
  the section, and the approval. General's row is written with the first entry that needs it. A
  claim on a part (compared as written, after trimming, in every section of the group) that an
  open claim of another member holds is stored `waiting`, its `wait` naming that claim
  (`bwakePlaced`).
- A **change** is a put with the id of an entry. It is refused when the entry is closed; unless
  the writer is its author, the owner of the AI that wrote it or an admin (the secretary may only
  close, with the same words); when `kind`, `req`, `task` or `what` differ; when an AI changes
  what a person approved without a `card`; and when it changes nothing. A put with status
  `closed` closes the entry and clears its veto.
- **Approval.** A person's agreement or decision is approved by the person who writes it. An AI's
  is approved only through `card`, a decision card that a person decided, which names the approver
  (`by`, `at`, `card`); a card the secretary settled (`body.settled`) is refused with `conflict`
  because its `by` is an AI (`bputCard`). `board ok` is a person's: it approves an agreement or a decision, and lifts
  a veto when it is by who gave the veto or by an admin. `board veto` is a person's too, on an
  entry that is neither closed nor vetoed: the entry becomes `vetoed`, loses its `wait` and
  keeps who, when and why.

**Wake-ups** (`board_wake.go`). The finisher `board` runs on a result with a row of a task, a
requirement or an entry and leaves any other as it is. For each entry written it applies the
rules that follow from it, then closes an open question that an open agreement or decision names
in `refs` (`answered`), closes each open blocked entry whose `refs` are all settled (`unblocked`,
until nothing more closes), and counts the rounds.

- **The six wake-ups** are items with `why` `board`, `req`, `entry` and the code that says the
  case: `asked`, `answered`, `changed`, `unblocked`, `claim_free` and `vetoed`. The first is for
  each AI newly named in an open question, the second and the fourth for the author of the entry
  the home closes, the third for the AIs a changed, closed or vetoed agreement or decision names
  (without a name, every AI at work on its requirement), the fifth for the author of the oldest
  claim that waited for a part that an end freed, the sixth for the writer of an entry that was
  vetoed. A new agreement or decision wakes nobody.
- **Who is reached** (`reaches`): an AI that takes part in the requirement as the result leaves
  it, once for an entry in one result, never the AI that signed the command, and, while the
  requirement's meeting runs, never one of its attendees, the secretary included. The item names the task whose
  session gets it: the entry's own when the AI is its assignee, else the oldest active
  or paused task of the requirement that the AI takes part in.
- **Claims.** A claim that begins to wait is told to the secretary (`notice` `claim_conflict`). When
  the claim that held a part ends, closed or vetoed, the oldest claim that waited for it opens
  with a version of `boardSystem` and its author is woken (`claim_free`), and the other claims
  that wait for the part name the new holder.
- **Rounds.** A `board` command of an AI steps each task that an item of the result names, as a
  mention in the thread does (row 21 of the task machine); one of a person steps each task of the
  entry's requirement that has counted rounds, as a text of a person does (row 22). One command may
  pause several tasks at the limit: the id of each system message follows from the nonce and the
  task.

**The choices of a brief** (`cmd_brief.go`). Each task may carry `model` (at most 100 code
points), `effort` (at most 32), both without control characters, and `why` (one line of at most 200
code points), and the brief a `lookup` that has `at` exactly when `online` is true; else
`bad_request`. A `confirm` with an `arg` gives every task row the `model` and `effort` of its
entry in that list (`""` is no value); one without gives each the values of its brief task
(`briefChoices`).

**What the assignee offers** (`offers.go`). `post/brief` (`briefOffers`) and `task add`
(`taddOffers`) refuse with `conflict` a `model` or an `effort` that is not among the `offers` of the
assignee's row ([profiles](../../planning/contracts/step-3/profiles.md) section 9). The message goes
to the secretary as the answer of its tool, so it names the valid ones and says that leaving the
field out takes the AI's default. `offersFault` lets a model pass that is listed or contains a listed
id, checks an effort only against a model that is listed itself, and refuses no model while the list
is empty or has `offersMost` entries, where a host cuts it. The choices of a person (`confirm`,
`member set`) do not go through it: a person may name what a CLI takes without listing it.
`task assign` refuses nothing for it: when the assignee changes, `offersKept` gives the row what the
new one offers of the task's `model` and `effort`, and an AI on another CLI keeps nothing when its
list does not have the model the task would run with.

**Briefs in a requirement** (`brief_req.go`). `cmd_brief.go` calls it for what a brief says of its
requirement (`req`, `agreements`, and `after` of a task) and what a confirmed brief
writes beside its tasks.

- **By itself.** A brief that opens a new requirement has a title of 1 to 120 code points and no
  `entry` agreement (`breqNewReqFault`, checked in `breqShape` and after resolving `replaces`); an
  agreement is an `entry` and nothing else, or a text (the limits of an agreement) with the AIs it
  binds in `to`.
- **In the group as it is**, checked at the post and again at the confirm: the requirement exists
  and is not at stage `offered`, `meeting`, `archived` or General; `after` names tasks that exist
  and are not cancelled; an agreement names an open agreement or decision of the
  requirement, or binds members that are AIs; and the shared repository (`repoOK`, using the
  derived requirement id when opening one).
- **On confirm** each agreement becomes an entry written by the author of the brief and approved
  by who confirmed, or the entry it names is approved as it stands in a version by who confirmed;
  if the brief is not yet in `req.cards` (for a brief pending at upgrade time), `breqRows` appends
  it and emits the updated requirement row.
  No `board` item is queued for these entries, and the limits of the section are not checked. The
  tasks have `req` and `depends` made of the entries of the brief and `after`; a task that waits
  (`tskHeld`) is queued.

**Tasks of a requirement** (`cmd_taskadd.go`). `task add` is the secretary's, and row 2b of the
task machine (`OnAdd`). It is checked in this order: the
requirement, that the requirement is not archived and has a confirmed brief (the newest of its
`cards`), the id, a working AI as assignee, what that AI offers, each task of `after`, the shared
repository, and the limit of 3 tasks added since the brief (`origin` `added` and `brief` that card, cancelled ones
counted). The task is made as a task of a brief is, has its `task` message in the main line, and
the answer carries its `num`.

- **Choices and the report.** `model`, `effort` and `why` are checked as in a brief task
  (`taddShape`); `model` and `effort` go on the task row. In the same result, after the task and its
  `task` message, the home writes the main-line `summary` `{"added", "model", "effort", "why"}` by
  `system` (`taddReport`, its id from the command's nonce), which queues no item and no reminder.
- **The stage** is written by the finisher `stage` ("What the seam does by itself").

**The meeting** (`cmd_meeting.go`, `meeting_timer.go`). `post` kind `meeting` is the secretary's.
It names 1 to 4 working AIs once each and a requester who is a person. Without a requirement it
makes the requirement with `reqNew` (stage `offered`, or `meeting` when `start` is `true`) and writes the card, the row and the group
row; with one, only for a requirement that is not General, not archived, has no meeting running and
no meeting card pending. The card is `pending`, or `started` when `start` is `true` (direct start by the secretary without `act`, queuing the first `meet` item, colleague-AI `confirm` cards and no web-push reminder since `wpushReminds` reminds only on `pending` meeting cards). `recommend` is `start`, `skip` or absent, and
`reason` one line of at most 200 code points that only a `recommend` may have (`meetAdviceOK`, which refuses both when `start` is `true`);
both are kept on the card as signed.

- **`act start`**, by the requester or an admin: the card is `started` with the attendees of `arg`
  or its own, the requirement's `meeting` is set (round 1) and `offered` becomes `meeting`,
  `cfmMeetCards` writes the cards for AIs whose owner's word the starter lacks, and the first
  speaker gets an item `meet`. **`skip`** decides a pending card `skipped`, moves `offered` to
  `planning` and tells the secretary. **`stop`** ends a started meeting with `end` `stopped`.
- **Turns.** The order is the attendees as listed and the secretary last. An AI is eligible when
  its member row is neither `offline` nor `limited` and `cfmMeetAllowed`; the others are passed
  over, not ready. `req pass`, by the AI whose turn it is (`meeting.at`), notes `ready` when
  sent and gives the turn on. When a round ends, `round` grows and `ready` is emptied. The meeting
  ends when everyone in the order is ready (`end` `ready`), after round 3 (`rounds`) or on a stop:
  the card becomes `ended` with `end` and `rounds`, `meeting` is cleared, a requirement at
  `meeting` goes to `planning`, and the secretary gets the notice `meeting_ended`.
- **The finisher `meeting`** empties `meeting.ready` of a requirement with a running meeting when a
  result writes a version of an entry by a person.
- **The timer `meeting`** passes over the speaker at `meeting.at` when its member row is offline or
  limited, or 15 minutes have passed since its turn began; it is silent while the group is paused.
- **The reminder.** A new meeting card is a Web Push reminder to its requester
  (`wpushExtractors`).

**Timers** (`board_timers.go`). Both are silent while the group is paused.

- **`claims`** closes an open or waiting claim that has a `task`, with the version `released` of
  `boardSystem`, when its task is final or its author is no longer the task's assignee
  (at once, no notice), or, with the notice `claim_released` for the secretary, when its author's
  member row has been `offline` or `limited` for 30 minutes, its task has failed or has been
  paused for 30 minutes, or its task is `active` with no wait and `activity` is older than twice
  `limits.idle_notice_minutes`. A claim without a task is not released.
- **`board_stale`** queues the notice `board_stale` for the secretary for an open blocked entry
  or question whose current version is 30 minutes old, once for each version: `State.stale` holds
  the versions told, in memory, and its `After` hook writes it once the notice is committed.

**Cost** (`req_cost.go`). The finisher `cost` runs last and counts every item of the result that
has a `req`, or a `task` with one, or else names in `msg` a card of a requirement (a meeting card
or a brief with `req`, or a confirm card about one: `rcostCardReq`), for its AI in the
requirement's `cost`: `meet` for an item with `why` `meet`, `work` for the others, the secretary's
notices and its `confirmed` items of a skipped meeting or a decided brief included. General has no
cost; the mention of a request in the main line comes before its requirement and is General's. When
the sum reaches `cap` and `over` is false, `over` becomes true and the home writes the main-line
`system` message `req_over`, which mentions the requester, and queues the notice `req_over`,
counted too. Nothing stops.

**Requirement commands** (`cmd_req.go`). `req set` changes the title (one line, 1 to 120
characters), the cap (not negative), or both, of a requirement that is not archived and is not
General. It is by the requester or an admin, and a person only. A cap of 0, or above what is spent,
clears `over`. `req archive` is by the secretary, the requester or an admin: a non-empty `keep` from the
secretary is refused with `forbidden`, and archive is refused while a task of the requirement is
not final or a meeting card is pending. It sets the stage `archived` and `archived`, marks any
`pending` or `revise` brief of the requirement `superseded` (`briefSupersedePending`), and writes a
`note` row `REQ-<num>: <text>` for each entry of `keep`,
which must be an entry of the requirement, skipping any whose text is already in the group's live
context notes or duplicated in `keep`. The entries leave the state with the archive
("What the seam does by itself").

## Retention

`retention.go` exports `Retain(tx, now)`, which reads `retention_days` from SQLite `setting`
(defaulting to `90` when absent) and calls `tx.Retain(time.UnixMilli(now), days)`
([storage](../../planning/contracts/storage.md) sections 2 and 4). The daily node schedule in
`internal/node` calls `Retain` once a day per node.

- **What remains.** In one transaction the store raises `grp.purged` to the highest `seq` among
  aged-out `gone` markers before deleting those markers, keeps `pending` and `asked` cards, keeps `note`
  rows (`keep = 1`), and deletes older messages and final (`done` and `cancelled`) task
  rows whose `mt` is before the cutoff.
- **In-memory tasks.** After retention deletes rows from the store, finished tasks stay in the
  in-memory state (`State.Tasks`) until restart ([issues](../../issues.md)). `grp.num` keeps the
  highest task number given out, so task numbers are not reused after restart.
- **The board** ([board](../../planning/contracts/board.md) 2.6;
  [store](../store/README.md)). A requirement that is not archived keeps its row, its entries,
  their versions and the messages in its `cards`, whatever their age. The entries and versions of
  an archived requirement leave once it has been archived for `retention_days`, its row once no
  task names it, and the closed entries of General with their versions `retention_days` after
  their last change. As with tasks, an archived requirement's row and a closed entry of General
  that retention deleted stay in `State.Reqs` and `State.Board` until a restart; `settled` reads
  a closed entry and one the home does not hold alike.

## Web Push

`webpush.go` holds the `push` command, the `"push"` hook of `After` and the loop's startup and
shutdown hooks ([commands](../../planning/contracts/commands.md) 1.7;
[storage](../../planning/contracts/storage.md) section 1, `push_sub`):

- **Command.** A payload that decodes as `proto.PushOff` (`off: true`) deletes the signing device's
  row from `push_sub`; any other payload decodes as `proto.PushOn` (`bad_request` otherwise), checks
  that `sub.endpoint` is a public `https://` URL without userinfo, `%`/zone, `localhost`/`.localhost`,
  or non-public/special-purpose IP literal (`bad_request` otherwise), and writes `push_sub` through
  `Result.Writes`.
- **Memory, startup and shutdown.** Subscriptions and the active `*Loop` are held per `State.Home`
  under a leaf mutex (`wpushMu`, which never calls `Loop`, `Store` or HTTP). `StartLoop` loads
  `push_sub` from `LoopConfig.Store` for `LoopConfig.Home` before starting group goroutines,
  `After["push"]` updates memory only after transaction commit so a rolled-back write leaves memory
  unchanged, and `Loop.Close` drains in-flight Web Push deliveries on `Loop.wg` before detaching.
- **Eligibility and delivery.** For each newly created `proto.MsgRow` (`Pos == Seq`), `After["push"]`
  extracts one reminder kind (`approval`, `decision`, `brief`, `confirm`, `meeting`, `done` from `summary`, or `mention`
  from any other message kind), filters for offline subscribed devices of concerned group members
  that remain valid in `State.Logs`, re-checks `wpushValidEndpoint` before dialing (skipping legacy
  or imported non-public endpoints), encrypts `proto.Reminder` JSON (without HTML escaping) via
  RFC 8291 (`webpush-go`), and sends each request in its own goroutine with a 5 s context timeout
  using `LoopConfig.PushClient` when set or `wpushDefaultClient` (which refuses HTTP redirects and
  blocks dials to non-public/special-purpose IPs via `net.Dialer.Control`).
  Confirmation reminders go to `body.to`, name the AI in `who`, and omit `title`. A `system` row that
  mentions people (`task_failed`, `login_invalid`) names the AI of its body, or the assignee of the
  task of its body with that task's title, and carries its code. The `msg` of a message in a task's
  thread alone is the task's id (`wpushTarget`). A decision card reminds when it is written
  `pending`: created so, or handed on from `asked` by `refer` or the hand-on; one created `asked`
  and the report of an added task remind nobody (`wpushReminds`).
  A `404` or `410` response drops that subscription in memory and from `push_sub` if not replaced
  since.

## Known limitations

- The jobs of a group have no bound (`math.MaxInt`) so control jobs (`Attach`, `Detach`, `device`
  events) are never dropped; sessions bound unanswered commands at 64 per connection, `Ack` waits
  for its group, and waiting ticks coalesce to one per group ([issues](../../issues.md)).
- A device of a member of another group on the same home is answered `unknown_device`, not
  `forbidden` ([issues](../../issues.md)).
- A device held by the logs of two people is read as the device of the one with the lower user id
  ([issues](../../issues.md)).
- `activity` counts the first and the current version of an entry, not a version of the assignee
  that another version followed ("The group board" above).
- `State.stale` is in memory: after a restart the secretary is told again of each open blocked
  entry or question that is still 30 minutes old, as for quiet tasks.

## Verification and sources

`go test ./internal/home` covers every statement of the seam through its exported entries, with
fakes of `Receipts`, `Disk` and `Write` in the test files and one test on an in-memory store.
`features/home.feature` holds acceptance tests A2.3 and A2.4
([acceptance](../../planning/steps/step-1-acceptance.md)); its steps apply a command of their own
to a store in memory to test the seam independently of the command handlers. The choices behind the seam are in
[the decision record](../../docs/decisions/implemented/architecture/2026-11-20-home-command-seam.md).

The run loop is covered through its entries by `run_test.go`, `run_push_test.go` and
`run_disk_test.go`, on a store in memory with clients that keep, hold or refuse their frames, and
`diag_test.go` reads the lines of the diagnostics events from the standard logger and
checks each once with its fields, and `rows.send` before the `cmd.reply` of one command;
`run_internal_test.go` pins its arithmetic: where a frame is cut, when an item is due, how many
values a queue takes. `features/home_run.feature` holds the home half of acceptance test A2.1 and
a restart, with commands of its own. The choices behind the loop are in
[its decision record](../../docs/decisions/implemented/architecture/2026-11-21-home-run-loop.md).

`inbox_test.go` pins every frozen `item-*.json` wire shape, `msg` and `task` row copies, multi-item
`inbox` frame batching to the `ctl` byte limit, `Loop.Ack`, and the `wakes_per_hour` hold and
release, with what it does not hold. `features/home_inbox.feature` holds the home half of A3.10 and the hourly wake-up cap.

`machine_test.go` has a case for every row of the task machine, for every rule of its section 2
and for the refusals, holds every event from every sender against a task that is final, and covers
every statement of `machine.go`. `features/home_machine.feature` holds a card decided while a task
is paused and reassignment while paused.

`cmd_group_test.go` and `cmd_member_test.go` send `group/create`, `group/set`, `member/add_ai`,
`member/set` and `member/remove` through `Commands.Apply` with fakes of `Receipts` and `Disk`,
covering every refusal, boundary, follow rule and secretary transition. `features/home_group.feature` holds the
home command part of A2.1 and the member-removal part of A5.18, and `features/home_profile.feature` holds the home rules of A10.8, A10.10–A10.12 and A10.29–A10.31.

`cmd_brief_test.go` sends every command of the briefs through `Commands.Apply` with fakes of
`Receipts` and `Disk`, with a case for every refusal and branch. `features/home_brief.feature`
holds acceptance tests A5.2, A5.6 and A5.15 for the home: its steps send the commands through
`Commands.Apply` with a `Disk` in memory. `TestBriefConfirmQueuesTasksBehindABusyFolder` holds
the brief half of A5.20.

`cmd_task_test.go` sends `task` `start`, `assign`, `pause`, `resume`, `cancel`, `fail`
and `preempted` through `Commands.Apply` with fakes of `Receipts` and `Disk`, pinning every refusal,
card transition, retirement filter, thread-feedback page boundary and system message, and the
home half of A5.20: a task queued behind a busy folder, what counts as one folder, the refusal of
a started task for a busy folder, the tasks that start when a folder is free, and their order; and
`cmd_task_internal_test.go` pins `tskSender`. `features/home_task.feature` holds acceptance tests
A5.5, A5.7 (home half), A5.15 (`task fail` twice) and A5.18 (home commands) through `Commands.Apply`,
and the `model` and `effort` of a task handed over to another CLI, whose cases are in `offers_test.go`.

`cmd_post_test.go` and `cmd_note_test.go` cover every branch and boundary of the four `post` kinds,
`note` and `forget` through `Commands.Apply`, including the 200-character UTF-8 thread preview, the
shared `mentions` rule and `UnexpectedNulls` on the rows written. `features/home_post.feature` holds
acceptance tests A2.1 (message and item push across connected browsers and a host) and A5.14
(retention keeping notes, and `forget` replacing a note with a `gone` marker) on
`StartLoop` over an in-memory store. `features/home_correct.feature` holds corrections: of the
owner's own AI, of another owner's AI (confirmed and denied), by a listed person, and of a finished
task.

`cmd_card_test.go` exercises `post/approval`, `post/decision`, `act/approve`, `act/deny` and
`act/choose` through `Commands.Apply` with fakes of `Receipts` and `Disk`, covering main-line and
task cards, wait recomputation and refusals, and `cmd_card_internal_test.go` covers `tskPending` on card rows,
`cardChoiceOK`, `cardPoster` and `cardItems`. `features/home_card.feature` holds the home half of
acceptance tests A4.1 and A4.2, decision priority and free-text override.

`card_asked_test.go` covers the four conditions of `asked`, `settle` and `refer` with every
refusal (a secretary whose owner is not in `to`, an AI that is not the secretary, an option the
card lacks), a person's `choose` while `asked`, the hand-on at exactly 5 minutes of `mt`, none
while paused and at once on resume, and the notice's retirement. `features/home_secretary.feature`
holds the same flow on the running home, and the report of an added task in its transaction.

`cmd_summary_test.go` sends `post/summary` through `Commands.Apply` with fakes of `Receipts` and
`Disk`, covering the body the home fills, every refusal and the thread preview.

`ev_device_test.go` covers every branch and boundary of `Events["device"]`, including ignored event
types, empty, human-member and unknown-user slices, version boundaries and online/offline
`GroupsChanged` transitions.

`cmd_report_test.go` sends `post/report` through
`Commands.Apply` with fakes of `Receipts` and `Disk`, pinning every refusal, boundary, retirement,
branch/commit check, and the rows of a completed submission with the tasks it starts, and checking
`proto.UnexpectedNulls` on the rows written. The scenario "Completion reports complete the task and update the task
thread" of `features/home_post.feature` and the report scenarios of `features/home_machine.feature`
hold the home half of a report.

`cmd_hostev_test.go` checks `member/status` against the wire golden files, state and `since`
transitions, the four host event codes, the owner's mention of `login_invalid`, `login_invalid` and `rate_limited` secretary notices, refusals, and
`HostOfflineEvent` both directly and when taker connections end on `StartLoop`.
`features/home_hostev.feature` holds the home half of acceptance test A3.6 together with the four
host event codes, secretary notices and host disconnection.

`sync_test.go` covers `Loop.Sync` against an in-memory and file-backed store: wire frame shapes,
cold content deduplication and `seq` order, exact boundaries of `since`, `purged` and the 1,000-row
delta limit, 60 KiB batching, `state_only`, concurrent writes while the first read is in flight,
refusals, detached connections and store failures; `run_internal_test.go` covers `runReader` and
`runErr`. `features/home_sync.feature` holds acceptance test A2.2 (delta, 1,500-row reset with
newest 50 and an older pending card, purge-mark reset, `state_only`) and the first-read cut of A2.7.

`trace_test.go` produces the signed task transcript of
[trace-task.md](../../planning/flows/trace-task.md), `internal/proto/testdata/trace-local.json`:
it sends its seven commands through `Commands.Apply` at each command's `ts`, writes
each result to a store in memory, commits it, and records the answer, the `rows` frame and the
`inbox` frames that `runLotOf` makes, acknowledging each item. It fails when the file differs from
that; `go test ./internal/home -run TestTaskTraces -update` writes it, and
`go test ./internal/proto -update` then writes the facts of that example into `wire.json`.

`fetch_test.go` exercises `Loop.Fetch` across thread pages, `note`, `preset` and `kb` pages, single-row
reads, exact 61,440-byte boundaries, page bounds checks, group access checks, detached connections
and store failures. `features/home_fetch.feature` holds the scroll-back scenarios of A2.2 and the
deleted-row scenario of A2.7.

`cmd_pause_test.go` covers `group/pause` and `group/resume` through `Commands.Apply`: the admin
check, both repeats, the rows, and row 24 over tasks with and without waits and a task that is done. `features/home_pause.feature` holds the home half of acceptance test
A4.7 on `StartLoop` over an in-memory store.

`rounds_test.go` covers `jump`, the `quiet` timer, `After["quiet"]`, and rows 21 and 22 through
`Commands.Apply`, `Table.Add` and `StartLoop`, including delivery after a rounds-paused task is
resumed, stops and is resumed again, and wake-up cap ageing. `features/home_rounds.feature` holds acceptance tests A5.8,
A5.11 (home half) and A5.16 over `StartLoop`.

`cmd_call_test.go` sends `post/call` and `post/reply` through `Commands.Apply` with fakes of
`Receipts` and `Disk`, checking the golden shapes, `UnexpectedNulls`, the 200-character preview,
elapsed-time clamping and every refusal boundary. `features/home_call.feature` holds the
home half of acceptance tests A6.3 and A6.4.

`retention_test.go` covers `Retain`: default and configured `retention_days`, store error
propagation, protected rows, and the purge mark with `Loop.Sync` reset.
`features/home_retention.feature` holds acceptance test A2.5 and the retention half of A5.14.

`member/add_person` ([people](../../planning/contracts/step-2/people.md) 2.5) is by an admin, else
`forbidden`. The node holds the log of a person while they are a member of a group homed on it, so
no entry in `Disk.DeviceLog(user)` is `not_found`; a person who is a member of this group already,
a taken `name`, a taken member or message id (`n`), or a log containing an `add` for a device
already valid in another person's log (`State.deviceTaken`) is `conflict`, and an empty `name` is `bad_request`. It
writes what `join` writes (`peopleEnter`): the member row with `online` true and `last_seen` the
home's time, as for a person who joined; a `device` row per entry of the log; and `member_joined`
with `by` the admin. It writes nothing to `device_log`, which holds the log already, and uses no
invitation. `GroupsChanged` makes the loop push `groups` to every connected device, the person's
among them. `cmd_people_test.go` covers both commands with every refusal, and
`TestPeopleAddReachesThePersonsDevices` holds the home half of A9.46 on `StartLoop`.

`people_seam_internal_test.go` covers joining dispatch. `people_seam_test.go` covers
`LoopConfig.Invite` (including `Store.Write` re-entrancy freedom on `Invite` and `ReplayInvite`),
`(*Conn).SetJoining` admission callbacks, and the code on `StartLoop`: the read of `invites` in each
command's transaction, after a restart and at the code's end, and the calls of
`LoopConfig.CodeChanged` (`TestLoopKeepsTheCodeAndTellsTheNode`). `cmd_people_test.go` covers `code`
and a `join` by code with every refusal; `features/home_people.feature` holds the home halves of
A9.47, A9.48, A9.50 and A9.52, reading `c.Code` from a store's `invites` by hand, as it fills in
`c.Joining`.
`TestLoopReplayedJoinAdmitsNothing` and `TestLoopReadsTheInvitationsByPerson` (`people_seam_test.go`) hold
that a replayed `join` runs no `Admit` and that only `invite` and `join` read `invited`.
`cmd_people_invited_test.go` covers `invite` with `op` (`person`, `off`, `list`, their limits,
form checks and repeats), a `join` on an invitation by person with every refusal, among them a named
device under another person, and `member set` with `acct`; `features/home_people.feature` holds the
home half of 2.8 and `features/s2_people.feature` the invitation by person end to end.
`webpush_test.go` covers `push`, `After["push"]`, `StartLoop` subscription loading and `Close`
drain, RFC 8291 decryption, per-browser eligibility and revocation, and `404`/`410` eviction in
memory and `push_sub`. `features/home_webpush.feature` holds the backend half of acceptance test
A8.3 against a local HTTP push endpoint, verifying that wire payloads are ciphertext only and
decrypted reminders hold neither message text nor commands.

The seam of the group board is covered by `req_test.go`, `req_stage_test.go` and
`board_rows_test.go` (the helpers, each condition at its bound), `board_seam_test.go` (the keys,
`Commit`, the finishers on a command, a timer and an event, the rows in a push, a read and a
restart, `fetch` of kind `board` and `rev`), `inbox_test.go` (the items `board` and `meet` against
their golden files), `cmd_group_test.go` (`repo`) and the confirm tests (the cards and turns of a
meeting). `features/home_sync.feature`, `home_fetch.feature` and `home_retention.feature` hold
A12.1 to A12.3 ([board acceptance](../../planning/steps/board-acceptance.md)).

The files of the board have a test file each, through `Commands.Apply`, the timers and the
finishers: `cmd_board_test.go` and `board_wake_test.go` (every check of a put in its order, the
approvals, the six wake-ups, the claims that wait, the rounds), `brief_req_test.go`,
`cmd_taskadd_test.go` (the checks of `task add`), `cmd_meeting_test.go` and `meeting_timer_test.go`, `board_timers_test.go`,
`req_cost_test.go` and `cmd_req_test.go`; `cmd_report_test.go` and `cmd_summary_test.go` cover the
branch and commit of a report and the summary of a requirement. The acceptance tests of the board
are in [board acceptance](../../planning/steps/board-acceptance.md): `features/home_board.feature`
holds A12.4 to A12.15, `home_meeting.feature` A12.16 to A12.25, `home_brief.feature` A12.26 to
A12.29, `home_req.feature` A12.30 to A12.38, `home_board_timers.feature` A12.39 to A12.43 and
`home_req_cost.feature` A12.44 to A12.48.

`features/home_board_steps_test.go` is the fixture that every home feature of the board shares:
a home with the tables of a node over a store in memory, with Alex, Bob, a secretary and three
working AIs, and on request REQ-1 in work. A step file gets the world of its scenario with
`homeBoard(sc)`. A `Given` writes rows straight into the store (`seed`, `putReq`, `putTask`,
`putEntry`, `nextEntry`, `setTask`, `setMember`), so no feature needs the commands of another
unit; `send` signs and sends a command, `result` runs rows and items through the running home as
an event's result, `tick` runs the timers, and `req`, `task`, `entry`, `rev`, `items` and `queued`
read what the home wrote. Its common steps say "the board home answers …" and "the board home has
queued …": the steps "the home answers …" and "the home has queued …" belong to
`features/home_brief_test.go`, and the suite refuses a step that two files define.
