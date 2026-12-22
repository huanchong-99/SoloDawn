# SQLite store

`export.go` writes a standalone SQLite snapshot containing one group's rows
(including markers), counters, unacknowledged inbox and its people's device
logs and push subscriptions; no `setting`, so no invitation code. A move removes the group's
data, deletes its entries of the `invites` and `invited` settings (its invitation code and its
invitations by person end) and records its new device in the `moved` setting. `DeleteGroup` removes
a group's data and its `invites` and `invited` entries in one write transaction and records its
human members' user ids under the `deleted` setting (leaving `receipt` untouched). Import binds the group to the receiving node,
rebuilds the knowledge-base index, clears any `deleted` entry for the group, and assigns destination-local inbox IDs.
Receipts and session rows are not copied. The file's `PRAGMA user_version` is the node's schema
version; `ExportedGroup` and `ImportGroup` refuse a file of another version in one line (a file of
`v3.0.0-rc.1` has 0).

`Open(path)` migrates the node database and enables WAL for files. Six migrations run in order,
saved as `PRAGMA user_version`: `schema.sql` (the tables of
[storage](../../planning/contracts/storage.md)), `processed_offer` (`offers.go`), the
knowledge-base index, and `forget.go`, which deletes every group of the model before 2026-11-26
with its sessions, approvals, levels and the devices and push subscriptions of everyone but the
node's owner, and replaces `session.takeover_at` by `session.report` (storage section 7), and
the table `live` (`live.go`), and `session.untold`. A
database with a higher version is refused. Use
`:memory:` for isolated tests. Each `Write` callback runs on the one writer;
return its first error to roll back counters, rows, inbox items and receipts
together. Item numbering happens inside that callback, after allocating the id.

Allocate a sequence with `NextSeq` for each changed row. Use it as the new
row's `seq` and, for a new message, its `pos`; keep the original `pos` and
creation time on updates. Pass the resulting proto value to `Put`.

`Put` takes every row type of [rows](../../planning/contracts/rows.md), the three of the group
board included (`req`, `board`, `rev`; [board](../../planning/contracts/board.md) section 2). It
derives the index columns from the row's JSON: `final` is 1 for a task that is `done` or
`cancelled` and for a requirement whose `stage` is `archived`; the rows of the board leave
`thread`, `in_main`, `pending` and `keep` at 0, and an entry that is written again keeps its `pos`
and its first `ts`.

**State rows.** The state rows of a group are its `group`, `member`, `device`, `task` and `req`
rows and the `board` rows whose requirement is not archived (one condition, `stateRow` in
`home_reads.go`, on the `req` row of the same group). `StateRows` returns them without markers,
for a home that loads a group and for a first read; `Snapshot.StateAfter(after, upTo)` returns
those of a range of sequence numbers with their markers, for a `state_only` read from a cursor.
A `rev` row is never one.

A `Snapshot` (`read.go`, `kb.go`) pins the group's sequence and purge mark in the
writer's order. Read deltas (`AfterSeqUpTo`, `DeltaCount`), cold-sync sets
(`StateRows` and `Pending`, delegating to `Tx`), the state rows after a cursor (`StateAfter`),
pages (`PageThread`, `PageKind`, and for the board `PageBoard` and `PageRev`),
knowledge-base full-text search (`SearchKB`), or one live row
(`Row`, delegating to `Tx`) from it, then close
it. A page holds the rows below `before` in `pos` order, newest first; `before`
0 asks for the newest page. `PageKind` filters `"note"` to context notes without
a `type` and `"preset"` / `"kb"` to notes of that type. `PageBoard(req, …)` holds the written
entries of one requirement, archived or not, and `PageRev(entry, …)` the stored versions of one
entry. `Put` maintains the FTS5
`kb` table (with CJK character spreading) in the same transaction as `row`;
migration 3 creates it and fills it from `row`. `Row` returns `sql.ErrNoRows` when the row does not
exist or is a `gone` marker. A file-backed WAL reader does not block new
writes; the single-connection in-memory database must release its snapshot
before another transaction can run.

`home_reads.go` holds what the run loop of a home needs inside a `Write`: `Groups`,
`StateRows` and `Counters` to load a group, `LackingEntries` for an import, `Row`, `Thread`, `Pending` and `Queued` for
what a rule reads from disk, and `RaiseNum`, `Retire` and `Jump`. A read there sees what its
own transaction wrote, and never waits for the writer, which it runs on. `Invites(now)` returns
the open invitation codes by group from the `invites` setting
([people](../../planning/contracts/step-2/people.md) 2.6), each an `Invite` (`code`, `by`,
`expires`); an entry whose `expires` is not after `now` counts as none. The home reads it in every
command's transaction and the node at its start. `SetInvite(group, code, now)` stores a group's
code, or ends it with the zero `Invite`, and deletes every entry that has ended by `now`.
`invited.go` keeps the open invitations by person in the `invited` setting
([people](../../planning/contracts/step-2/people.md) 2.7): `Invited(now)` returns them by group,
each group's oldest first, each an `Invited` (`id`, `user`, `devs`, `name`, `acct`, `by`,
`expires`), without those whose `expires` is not after `now`; `SetInvited(group, list, now)`
replaces a group's list, drops a group whose list is empty and every entry that has ended;
`EndInvited(group, user, now)` ends one person's invitations to a group.

`live.go` keeps the steps of the AIs' work ([live work](../../planning/contracts/live.md) section 5).
`PutLive(group, step, more)` stores a step as it is passed on, beside its `more`, and reports false
for one that is there already, by group, AI and `n`. From a `Snapshot`, `PageLive` reads the steps
of one AI, newest first, optionally of one task or one kind, and `LiveStep` one step with its
`more`. The steps leave with the group, whether it is moved or deleted, and in `Retain` by their
`n`; an export does not hold them.

`offers.go` remembers applied signalling offers across restarts: `RememberOffer(signer, conn, ts, now)`
claims one offer and reports false when it was already claimed, and `HasOffer` asks. A claim
expires 120 seconds after the offer's `ts`. `receipt.go` keeps the replayable `Outcome` of each
accepted command by signer and nonce (with `expires` for an invitation by person): `PutReceipt` writes it inside the command's transaction and
`Receipt` returns `sql.ErrNoRows` for a command that was not accepted. `TypedNotes` (`home_reads.go`)
lists the live notes of one `type` of a group by name, or live context notes (`type ""`) by `pos`.

`Retain(now, days)` is the daily transaction's cleanup operation, not a scheduler. It deletes
what is older than `days` by the statements of [storage](../../planning/contracts/storage.md)
section 4, which includes the rows of `processed_offer` that expired and the `receipt` rows older
than 24 hours, whatever `days` is. A pending card, a note (and historical `review` rows kept via `keep = 1`), and a confirmed
brief, its tasks and their `direct` confirm cards while a task is not final, stay.
Of the board ([board](../../planning/contracts/board.md) 2.6): the `req`, `board` and `rev` rows
of a requirement that is not archived stay whatever their age, and so does every message named in
its `cards`; the `board` and `rev` rows of an archived requirement leave once its `archived` time
is older than `days`, and its `req` row with or after them, once no task row names it in `req`;
a closed entry of General (the entry's `req` is the group's id) leaves with its versions once its
last change (`mt`) is older than `days`. None of these leaves a `gone` marker.
See [storage](../../planning/contracts/storage.md) and
[rows](../../planning/contracts/rows.md) for the schema and wire formats.

## Account database

`accounts.go` and `accounts_log.go` are the database of the account service of a rendezvous
([account](../../planning/contracts/account.md) sections 9 and 10), in the file of `--accounts`.
It is not the node database: `OpenAccounts(path)` migrates its own list (`accounts.sql`, version 1)
and enables WAL. It keeps one connection, so every method is one statement or one transaction and
writers queue instead of failing on the lock. `Accounts` implements the `AccountStore` interface of
section 10; a thing that is not there is the zero value, never an error.

`SignIn` without a link signs in to the identity's account, making one with a random id, and
sets its name, image and `seen`. With a link it adds the identity to that account, or moves it out
of an account bound to nobody, deleting that account with its sessions once it has no identity
left; it refuses, writing nothing, when the linked account already has the provider or the
identity's account is bound. In both cases a handle that another identity of the provider held
becomes empty there (`handle` is `COLLATE NOCASE`), and `Find` never matches the empty handle.
`OpenSession` deletes the sessions whose `expires` is not after the wall clock. `PinSession` pins
only an unpinned session, in one `UPDATE … RETURNING`. `CloseSessionsOf` deletes the sessions of
one account that are pinned to a device; a session of another account pinned to that device stays.

`Bind` and `Extend` store each of `entries` at the `ver` of its payload and replace the person's
`copy_device` rows by `valid` as a whole, then delete the `device_seen` rows of devices that are in
no copy. A `ver` that is already held fails on the primary key of `copy`, one that does not follow
the end of the copy fails too, and either rolls the whole call back; the account service writes one
person's copy at a time. `Bind` drops the copy and devices of a person the account was bound to
before, and always stores the newest claim. `Seen` stores a time only for a device of a copy, and
`SignIn` stores an image only together with its type.
