# Contract: live work

What an AI says and does while it works, shown to its group as it happens and
readable afterwards, and how far an AI is with a person's correction. Rules:
R-180, R-181. Decision:
[`2026-12-22-live-work.md`](../../docs/decisions/implemented/feature/2026-12-22-live-work.md).

The words of a correction and where it is sent are a `post`
(`contracts/commands.md` 1.3); its place in the work is the body of that
message (`contracts/messages.md` 2.12). Presence follows
`contracts/conventions.md` section 2.

## 1. In short

- The **host** of an AI turns what the CLI reports into **steps** and sends
  them to the group's home, once.
- The **home** stores them, passes them on to the browsers that watch the
  group, and answers who reads back.
- A browser watches and reads. It keeps nothing.
- Steps are no rows. They have no `seq`, no `sync` carries them, and a
  browser that does not watch gets none.

Every member of the group may read the steps of every AI of the group, the
secretary included: whoever may `fetch` its messages. There is no switch.

A takeover gives no steps: no driver runs then, and the platform never reads
a terminal (R-85). A client that shows an AI whose member row says `takeover`
says that its owner is working with it directly.

## 2. A step

```json
{"n":1798000000000,"ai":"<member id>","task":"<task id>","k":"say","text":"I change the rule and the example."}
{"n":…,"ai":"…","task":"…","k":"act","act":"run","text":"go test ./...","ok":false,"has":true}
{"n":…,"ai":"…","task":"…","k":"act","act":"edit","text":"web/bill.ts","ok":true,"add":12,"del":3,"has":true}
{"n":…,"ai":"…","task":"…","k":"doc","text":"docs/rules.md","has":true}
{"n":…,"ai":"…","task":"…","k":"msg","msg":"<message id>"}
{"n":…,"ai":"…","task":"…","k":"end","text":"completed","msgs":["<message id>"],"edits":2}
```

| Field | Value |
| --- | --- |
| `n` | the time on the host in Unix milliseconds, or the AI's last `n` plus 1 when that is not lower. It is the time of the step and the order of an AI's steps, and names the step together with `ai` |
| `ai` | the AI's member id |
| `task` | optional: the task of the session the step comes from. A group session has none |
| `k` | what the step is; the table below says which other fields it has |

| `k` | The step | `text` | Other fields |
| --- | --- | --- | --- |
| `say` | words the AI printed outside its tool calls, whole, as the CLI hands them over | the words | — |
| `act` | something the AI did, when it is over | what it was done to (next table) | `act`; `ok`, when the CLI said whether it worked; `add` and `del` with an `edit`, the lines added and removed, when they are known; `more` |
| `doc` | the text of a document (section 4) | its path | `more`, the whole text; without one the document is too long to show, or this is the text before its first change and nobody has it |
| `msg` | a turn gave the AI a message, as a `mention` | — | `msg`, the message id |
| `end` | a turn ended | `completed`, `interrupted` or `failed` | `edits`; `msgs`, when there are any |

| `act` | `text` | `more` |
| --- | --- | --- |
| `read` | the file | — |
| `edit` | the file | the change: hunks of a unified diff, each an `@@` line and then lines that begin with a space, `+` or `-`, without a file header |
| `run` | the command | the end of its output |
| `search` | what was looked for | — |
| `other` | the name of the tool | — |

- **`more` travels twice**: in `live.put`, and in the answer about one step
  (section 3). Everywhere else the step has `has: true` in its place. A step
  that never had a `more` has neither.
- A **file** is named by its path from the AI's folder, with `/` on every
  system; a file outside the folder by its absolute path.
- **`edits`** counts the `edit` steps of the turn whose `ok` is not `false`,
  and the documents that its commands changed, once for each command
  (section 4); it is there with every `end`, also when it is 0. Any other
  file that a command changed is not counted, and a CLI whose driver reports
  no actions gives 0. So a client never says that nothing was changed, only
  that no change was seen.
- **`msgs`** names the messages of the `msg` steps of the turn. The turn that
  goes on after an interruption (`flows/agent-turn.md` step 14 and section E)
  names those of the turn it continues as well. So does a turn that tells
  again what nothing came back for (`flows/agent-turn.md` step 7), a jump turn
  included; that makes no second `msg` step. So does a turn that completes
  with its task submitted, whatever came in between: no turn follows it. The
  `edits` are the turn's own all the same: the home adds up what belongs to a
  message (section 6).
- **A task that a turn starts takes the turn's messages over**, once the home
  has made it (`start_task`, `contracts/mcp-tools.md` section 1): a group
  session changes no file, so what a message asks for is done there. The first
  turn of the task names them, and from there on the rules above hold; no turn
  of the group session names them any more. There is no second `msg` step. Of
  two tasks that a turn starts, the first takes them.
- Limits, in bytes of JSON text as an approval counts them
  (`contracts/messages.md` 2.3): `text` of a `say` 8 KiB, and longer words are
  several steps; any other `text` 1 KiB, its beginning; the output of a
  command that worked 1 KiB, and of one that failed 4 KiB, its end; a diff
  8 KiB, its beginning; a document 40 KiB. So any step fits a `ctl` message
  with its `more`.
- A reader skips a step whose `k` it does not know, and shows an `act` it
  does not know as `other`.

## 3. Frames

All on `ctl`. The requests are answered as `contracts/conventions.md` section 3
says; the errors of all three are those of `sync` and `fetch`
(`contracts/datachannel.md` section 4), and `bad_request`.

### `live.put` (request, host to home)

```json
{"t":"live.put","id":21,"g":"Qm1…","steps":[ … ]}
{"re":21,"ok":true}
```

- `steps` holds one or more steps, those of one AI in the order of `n`, with
  their `more`, as many as fit the message.
- The home keeps a step when `ai` is an AI member of the group whose `host` is
  the sender, and leaves out any other without an error. A step it already
  has, by `ai` and `n`, changes nothing.
- What it keeps, and the `fix` that follows from it (section 6), is one
  transaction. Then it pushes, then it answers.
- The host sends one `live.put` at a time to a home. When the connection ends
  before the answer, it sends the same steps again once it is attached again.
- After an error the host drops the steps of that group and sends none for it
  until it attaches again: a home from before this contract answers
  `forbidden` or `bad_request` to every `live.put`.

### `live.watch` (request, browser to home)

```json
{"t":"live.watch","id":22,"g":"Qm1…","on":true}
{"re":22,"ok":true,"who":["<user id>"]}
```

- From the answer to `on: true` until `on: false`, the end of the connection
  or the end of the person's right to read the group, the home pushes this
  connection every step it keeps of that group. `on` set to what it is
  already changes nothing.
- `who` lists the people whose connections watch the group now, each once and
  the asker included, by user id (the `user` of a member row). After
  `on: false` it may be `[]`.

### `live` (push, home to browser)

```json
{"t":"live","g":"Qm1…","steps":[ … ]}
{"t":"live","g":"Qm1…","steps":[],"who":["<user id>","<user id>"]}
```

- `steps`: new steps, without `more`, those of one AI in the order of `n`.
- `who`, optional: the whole list again, sent to the other connections that
  watch the group when it has changed; `steps` is then `[]`. A person who
  opens a second connection changes nothing.

### `live.read` (request, browser to home)

```json
{"t":"live.read","id":23,"g":"Qm1…","ai":"<member id>","before":0,"limit":50}
{"t":"live.read","id":24,"g":"Qm1…","ai":"<member id>","task":"<task id>","k":"doc","before":1798000009000,"limit":50}
{"t":"live.read","id":25,"g":"Qm1…","ai":"<member id>","n":1798000002101,"before":0,"limit":1}
{"t":"live.steps","re":23,"ok":true,"steps":[ … ],"more":true}
```

- A page of the steps of one AI, newest first, without `more`: with `task`
  only those of that task, with `k` only those of that kind. `before` is an
  `n`: the page holds lower ones, and `0` asks for the newest. `limit` is 1 to
  100.
- With `n`, that one step and its `more`; `before` is then 0, `limit` 1, and
  `task` and `k` are not sent. `steps` is `[]` when the home does not have it.
- The home stops filling `steps` when the next one would exceed the message
  limit. The answer's `more` says whether older ones exist; it is `false`
  with `n`.
- An AI that has left the group can still be read.

A browser that opens the page, comes back after a break or looks at a
finished task does the same: `live.watch`, then `live.read`. In that order
nothing falls between the two; a step that comes by both is known by `ai` and
`n`. The computer of the AI may be off.

## 4. What the host sends

- `msg` and `end` come from the host itself, for every CLI it drives; `say`,
  `act` and `doc` from what the CLI's driver reports, and a driver that
  reports none gives none. Those of Claude Code, Codex and DSH do. An
  external AI has no driver and no steps (`contracts/step-3/external.md`).
- Not sent: what an AI does through the node's own tools, which the group
  sees where it happens; what a helper of the AI does inside its own call;
  reasoning.
- **Documents** are the files inside the AI's folder whose name ends in `.md`
  and that the AI changed, with a file tool or with a command. After the
  `edit` step, or that of the command, the host reads the file and sends its
  whole text as a `doc` step, so two changes in a row may give one.
- **What a command changed** the host finds by itself: no CLI tells it. It
  lists the documents in the folder, with their time and size, when a turn of
  a task begins, and compares after each command and at the end of the turn.
  It does not look into folders whose name begins with a dot, nor into
  `node_modules`, except at documents it has sent. A command that changed more
  than eight documents checked them out or unpacked them: only those the host
  has sent before are sent again and counted.
- So a document that somebody else changes while the turn runs is taken for
  the AI's. A command of a group session is not looked at: that session
  changes no file, and a task may run beside it in the same folder.
- An AI's folder that is the home folder of the computer's user, or holds it,
  is not searched, because macOS would ask that person for permission while
  the turn waits: only documents that a file tool changed are shown there.
- **The earlier text** is the `doc` step before, of the same AI and path. For
  the first change of a file that was there already, the host sends a `doc`
  step ahead of the `edit` or the command: with the text before the change
  when the CLI tells it, else without `more`, as always after a command. So a
  document with one version is a new one. What changed between two versions
  is worked out by the client.
- Steps wait at most half a second and are kept in memory only: what a node
  has not sent when it stops is lost.
- **Secrets** (R-137): `text` and `more` of every step pass the check of
  `contracts/local.md` section 8 before they are sent.

## 5. What the home keeps

The table `live` (`contracts/storage.md` section 1): every step, with its
`more`, for as long as messages are kept (R-135), and no longer than the
group. An export does not hold them (`contracts/step-2/export.md` section 2).

## 6. How far a correction is

A correction is a `text` with `body.at` (`contracts/messages.md` 2.12). The
home writes `fix` on its row (`contracts/rows.md` section 5) when it keeps a
step of the AI that the message mentions:

```json
"fix":{"s":"done","n":1798000012000,"edits":2}
```

| `s` | Written at | `edits` |
| --- | --- | --- |
| `got` | the `msg` step that names the message | — |
| `done` | an `end` with `completed` whose `msgs` name it | optional: the sum below, when it is not 0 |
| `stopped` | an `end` with `interrupted` or `failed` whose `msgs` name it | the same |

- `n` is the step it was written at. `live.read` with `before` one above it
  opens the work there.
- A later step replaces it: `stopped` turns into `done` when the turn that goes
  on has ended.
- `edits` is the sum of those of every `end` that named the message, because
  the turn that made the change may have been interrupted, and the one that
  goes on may have nothing left to do for it. The edits of a turn before the
  message came are not in it.
- A correction of finished work reaches the group session, and stays `got`
  until the task that the AI starts for it has had its turn (section 2).
- The AI is told to end its turn when it is done with the correction
  (`contracts/drivers.md` section 4), so `done` does not wait for the rest of
  its work, and `edits` does not count it. The turn that goes on after an
  interruption, or submits the task, is for both, and what it changes for the
  rest counts too.
- The row changes like any row: a new `seq`, pushed to every full reader. It
  makes no reminder, no round and no inbox item.

What a client can say of a correction, and nothing beyond it:

| What the rows hold | It means |
| --- | --- |
| a `direct` card for the message, `pending` or `denied` | the AI's owner has not answered, or refused |
| that card `expired` | nobody agreed while it could be answered, and the AI was not given it |
| no `fix` | the message was sent, and the AI has not been given it yet: it may be starting, paused, offline or taken over |
| `got` | the AI has it and is working, or has started a task for it that is still queued |
| `got`, and in the steps after `n` a change for this correction (below) of what it is about: a `doc` step of its document, or without one any `doc` step or `edit` that worked | the AI made the change, and its turn goes on. Only a client that holds the steps can say so |
| `done` with `edits` | the AI changed files after it. Whether that is right, the person judges |
| `done` without `edits` | the AI's turn ended, and no change of a file was seen |
| `stopped`, and the AI's row says `working` | the turn was interrupted, as for another correction, and the AI goes on: the same as `got`, with a change for this correction after the `msg` step that named the message; for a client that does not hold that step, `edits` say so as well |
| `stopped`, and the AI is in another state | the turn ended before it was finished |

**Which correction a change is for.** An AI can have several, each with a task of
its own, so a change after a correction need not be for it. It is when the turn
that made it is the correction's:

- The turn has ended: its `end` names the correction in `msgs`. A turn whose
  `end` does not name it was for something else.
- The turn is open: the steps before the change tell what its `end` will name,
  and the first of these that finds any decides:
  1. the corrections whose `msg` steps are in the turn;
  2. where the client holds an earlier `end` with the same `task`: those that
     were `stopped` at one, unless a turn of that task without `msgs` has ended
     since. The turn goes on with them;
  3. where it holds none, so that the task may have been started for a
     correction: those that are `got`, and those that were `stopped` at an `end`
     with `interrupted` and without a `task`, or at one that the client does not
     hold. After one with `failed` the AI does not go on by itself.

  The change counts for the one that is found, and by the third rule only when
  that one is `got`. When there are several, it counts for none of them until
  the `end`.
- A client that has not read back to that turn goes by the rows: `n` of a
  correction that is `done` or `stopped` is the last `end` that named it, so the
  change counts for the one with the lowest `n` after it. That can be the wrong
  one where a turn was interrupted after the change, as the row keeps only the
  last `end`.

## 7. Versions

The protocol version stays 6 (`contracts/datachannel.md` section 3): what one
side does not know, it drops or refuses, and the connection stays.

| Older | What happens |
| --- | --- |
| home | `live.watch` and `live.read` are answered `forbidden`, or `bad_request` to the owner's own devices; the client says that the computer keeping the group needs an update. `at` is dropped and the message is an ordinary one |
| host | no steps; a correction jumps the queue as any message can, and its row gets no `fix` |
| browser | it never watches, and shows a correction as an ordinary message |

## 8. Frozen shapes

| Golden file | Holds |
| --- | --- |
| `live-put.json` | a turn with every kind of step |
| `live.json`, `live-who.json` | the push with steps, and with people |
| `live-watch.json`, `live-watch-answer.json` | the request and its answer |
| `live-read.json`, `live-read-docs.json`, `live-read-step.json` | the newest page; the documents of a task; one step |
| `live-steps.json`, `live-steps-one.json` | the answers: a page, and one step with its `more` |
| `post-text-at.json`, `row-msg-text-at.json` | a correction, and its row with `fix` |

The types are in `internal/proto/live.go`, the schemas in
`web/src/lib/live_shapes.ts`; `Post` and `MsgRow` stay in
`web/src/lib/proto.ts`.

## 9. Measured, and not verified

Measured on 2026-12-22 on macOS in seven runs with real models, six with
Claude Code and one with DSH, each a task of 34 to 65 seconds with one
correction (`features/live_work_live.md`): 0.75 to 0.93 MB an hour of work from
the host to the home, and 0.37 to 0.68 MB an hour to each watcher. The runs
were short and dense; a longer task has more time without steps.

A home whose connections all pass the relay can reach the daily quota of its
device, 50 MiB (`contracts/rendezvous.md` section 3), and then its relayed chat
stops too. By the highest numbers that takes some 30 hours of work with one AI
and one watcher, and 6 hours with three AIs and three watchers.

Not verified: the steps of Codex with a real model, which were built from its
documentation; two people on two computers; the numbers above over the relay
itself.
