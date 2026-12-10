# Contract, step 2: people

How a second person comes into a group, by a link, by a code, by their
account or added by an admin, what the three roles may do, and how a
person leaves or is removed. It settles design point D-7 of `steps/parallel-plan-step-2-3.md`
and refines the row "People" of `steps/step-2-3.md`. Rules: R-134, R-136,
R-138, R-140.

This file adds to the step 1 contracts and changes nothing in them (section
8). Who decides what an AI does is `contracts/step-2/authority.md`.

## 1. Roles

A person's `member` row has `role` (`contracts/rows.md` section 2).

| Role | Who | May, beyond what the role above it in this table may |
| --- | --- | --- |
| `member` | every person who joined | read the group; `post`, `note`, `note_edit`, `jump`; `act` on a card that names them; add and remove their own AIs (`host.join`, `host.leave`); remove themself |
| `admin` | named by the owner | everything `contracts/commands.md` gives "an admin"; `invite`; `code`; `member add_person`; remove a person whose role is `member` |
| `owner` | the owner of the home node; the person of `group create` | set roles; remove an admin; `group delete` (R-15) |

- A group has exactly one owner, the owner of the home, and the role never
  changes: it is never given, taken or left, and a move takes the group to
  another node of the same owner (`contracts/step-2/export.md`).
- "Admin" in every contract means role `owner` or `admin`, as in step 1.
- A role is read from the row when a command is handled. Nothing is
  cached and no command is judged again after a role changed.
- A role belongs to the person. The AIs of an admin get nothing from it.

## 2. Commands

Home commands; `g` names the group (`contracts/commands.md`).

### 2.1 `invite`

`{"t":"invite","n":"…","ts":…,"g":"…"}`. By an admin. Result: `link`,
`expires`. This is the `invite` without `op`; with `op` it invites a
person by their account and makes no link (2.7). The home creates a pairing secret (`contracts/envelope.md`
section 6: 80 random bits, valid 10 minutes, used once), marks it as an
**invitation** for group `g` made by that admin, authenticates to its
rendezvous services and joins the room of the secret. It writes no row:
an invitation lives in memory and ends with the node process.

```
https://<web client>/#join=<secret>&g=<group id>&home=<device id>
```

| Part | Content |
| --- | --- |
| `<web client>` | the address the link of `pair.browser` uses |
| `join` | the secret, as section 6 shows it |
| `g` | the group id |
| `home` | the device id of the home, which the joiner connects to |

`expires` is the time the secret ends. An invitation admits one person
and is open until a `join` succeeds on it or that time is reached; no
command withdraws one. The receipt records that the command succeeded,
not the link: a repeat is answered `ok` with the original link while the
invitation is open, otherwise `conflict`, as for `pair.browser`.

### 2.2 `join`

`{"t":"join","n":"…","ts":…,"g":"…","name":"…"}`. By the device of a
joining connection (section 4), for the group of its invitation or code
(2.6). `name` is the name the person takes in this group.

The home accepts it when all of this holds:

1. The connection is a joining connection, for `g`, whose invitation is
   open or whose code is the group's open code (2.6): else `forbidden`.
   The connection of a device that an open invitation by person of `g`
   names is one too (2.7).
2. A device log was presented on this connection (section 4, step 7), it
   is valid, and at its end the signer `k` is a valid device: else
   `forbidden`. The person is the `user` of that log. The home judges the
   log it holds of that person, if any, with the entries the presented log
   adds to it (first accepted wins, `contracts/envelope.md` section 4).
   On an invitation by person that person must be the `user` of the
   invitation: else `forbidden`. Being one of its `devs` is not enough,
   since anyone can be told a device id.
3. That person is not a member of `g`, and `name` is unused in the group:
   else `conflict`. One exception, for a group restored from a copy
   (`contracts/step-2/export.md` section 4): a person who is already a
   member gets `ok`, nothing is written, and the invitation stays open.

A refused `join` leaves the invitation open. An accepted one writes, in
one transaction:

- a `member` row: `id` = `n`, `kind: human`, `user`, `name`, role `member`;
- one `device` row per entry of the person's log, and the log in
  `device_log` (`contracts/storage.md` section 2);
- a `system` message `member_joined` in the main line (section 6);
- the invitation is used up, a link or one by person alike; a code is not.

Then the home pushes `groups` to the connection, which from now on is the
connection of a member's device (section 5).

### 2.3 `member set` with `role`

`{"t":"member","n":"…","ts":…,"g":"…","op":"set","id":"<member id>",
"role":"admin"}`. By the owner. `id` is a person's row, not the owner's
own (`forbidden`). `role` is `admin` or `member`; anything else is
`bad_request`. The member row is updated. On a person's row `set` reads
`role`, or `acct` (2.8), and nothing else; on an AI's row it is the `set`
of step 1.

### 2.4 `member remove` of a person

`{"t":"member","n":"…","ts":…,"g":"…","op":"remove","id":"<member id>"}`,
the shape of step 1, with a person's row as `id`.

| Target's role | By |
| --- | --- |
| `member` | that person; an admin |
| `admin` | that person; the owner |
| `owner` | nobody: `forbidden` |

Refused with `conflict` while an AI of that person is assignee of a task
that is not final: reassign or cancel first, as for one AI.
Otherwise, in one transaction:

1. Each AI of that person in the group is removed as `member remove` of
   step 1 removes it: a `gone` marker, and for the secretary
   `group.secretary` cleared with `system` `no_secretary`.
2. The person's `member` row becomes a `gone` marker.
3. The person's `device` rows become `gone` markers. Their log leaves
   `device_log`, and the `push_sub` rows of their browsers are deleted,
   unless the person is the node's owner or a member of another group
   homed here.
4. A `system` message `member_removed` in the main line.
5. When the command is not by that person, the group's code ends, if one
   is open (2.6): the person removed may hold it. The person's open
   invitations by person to `g` end in every case (2.7); none is open while
   they are a member, since entering ends them.

The home pushes the state rows of this change to every connected node of
that person, as the last rows it pushes them of the group. It then pushes
`groups`, without this group, to every connected device of that person and
pushes them nothing more about it. A connection left with no reason of
`contracts/datachannel.md` section 8 is closed;
new signalling from those devices fails `unknown_device`.

- Not touched: what the person and their AIs wrote, and lists that name
  the person's user id (`allow` and `approvers` of other AIs,
  `body.approvers`, `body.to`). Those lists have no effect: the home
  answers `forbidden` to every command of a person who is not a member.
- A node whose home no longer lists a group, after rows that show its owner
  is not a member, ends the sessions of its AIs in the group as after
  `host.leave`, and forgets the group's rows and home. So does a node that
  was away, when its next `sync` of the group is answered `forbidden`, or
  when the group is named in `welcome.deleted` or `groups.deleted`
  (`contracts/commands.md` 1.1, `contracts/datachannel.md` section 2). The
  rows of a group that moved still have its owner (`contracts/step-2/export.md`
  section 3). A node that shares no other group with that home is refused its
  connection and does not learn of a removal it missed (for a deleted group,
  `contracts/datachannel.md` section 8 keeps former members' devices able to
  connect long enough to receive `welcome.deleted`).

A removed person may be invited again and gets a new member id. Stated
limit: removal ends access and takes nothing back. The person keeps
whatever their clients had read, and the folders their AIs worked in are
their own.

### 2.5 `member add_person`

`{"t":"member","n":"…","ts":…,"g":"…","op":"add_person","user":"<user id>",
"name":"Mina"}`. By an admin. It adds, without an invitation, a person the
home already knows (R-140; the owner's decision of 2026-11-26: a group is
created by choosing people). `name` is the name the person gets in this
group; the admin's client proposes the one the person has in another group.

The home accepts it when both hold:

1. It holds the device log of `user`, which it does exactly while that
   person is a member of another group homed on this node (2.4, point 3):
   else `not_found`. A person who is in no group here is invited by code or
   by link.
2. The person is not a member of `g`, and `name` is unused in it: else
   `conflict`.

It writes, in one transaction, what an accepted `join` writes (2.2),
without an invitation:

- a `member` row: `id` = `n`, `kind: human`, `user`, `name`, role `member`;
- one `device` row per entry of the person's log;
- a `system` message `member_joined` in the main line, with `by` = the
  admin (section 6).

Then the home pushes `groups` to that person's connected devices, as it
does whenever the list of groups a peer may read changes; a device that
connects later gets the group in `welcome.groups`
(`contracts/datachannel.md` section 3). Those devices are admitted on this
node already, as devices of a member of another group here (section 5).
Their browser then sends `home.add` to the person's own nodes, as for any
group homed on another person's computer (section 7, point 2), so that an
AI of theirs can join.

There is no consent step: the person leaves with `member remove` on their
own row (2.4), and no AI of theirs is in the group until they add it
(`risks.md` K-36).

### 2.6 `code`

An invitation code admits any number of people for a limited time (the
owner's decision of 2026-11-27). A group has at most one. It is a pairing
secret in form (`contracts/envelope.md` section 6).

`{"t":"code","n":"…","ts":…,"g":"…","op":"new","hours":24}`. By an admin.
`op` is `new`, `off` or `show`; `hours` is there with `new` alone.

| `op` | Effect | Result |
| --- | --- | --- |
| `new` | `hours` is an integer from 1 to 168, else `bad_request`. The group's code, if one is open, ends. The home creates a secret, marks it as the **code** of `g` made by that admin, with `expires` = its clock + `hours`, stores it (`contracts/storage.md` section 2, `invites`), and hosts the room of the secret, with its `pair` message as `data`, on its own handler and on each rendezvous it uses that says `hosts` (`contracts/rendezvous.md` 2.1) | `code`, `expires` |
| `off` | the group's code ends; with none open, nothing changes | — |
| `show` | nothing | `code`, `expires` while a code is open, no field otherwise |

- `code` on the wire carries the 16-character secret as shown, with hyphens.
  The shared code shown and typed by people appends the home's 12-hex-digit
  fingerprint (`contracts/envelope.md` section 2) in three groups of four
  (28 characters total, e.g. `7K2M-9QXD-4F8T-WB3N-3F9A-0C21-77BE`).
- A code is **open** from `new` until it **ends**: `off`; a later `new`;
  the home's clock reaches `expires`; a person is removed by another
  (2.4); the group moves (`contracts/step-2/export.md` section 3). Ending
  deletes the stored entry, leaves the room, and closes the joining
  connections of the code whose person is not a member. It removes nobody.
- `new` is `ok` once the code is stored, whether or not a rendezvous is
  connected. The home hosts the room on each path when that path
  connects, also after a restart. Answered `full` on a path, it does not
  host the code there until that path connects again; the code stays
  open. While the home is off nothing answers the code.
- The receipt of a `code` command records that it succeeded, never the
  code. A repeat is answered `ok` with no field; the client sends a new
  `show`.
- `readCode` removes white space from what a person typed or pasted into the
  join field, then `parseInvitationCode` requires all 28 characters (16
  pairing-secret characters followed by 12 uppercase hex fingerprint digits,
  with hyphens ignored and `a`–`z` upper-cased) and the client accepts only
  a `pair` card whose `k` matches that fingerprint.

### 2.7 `invite` by person

An admin invites a person the account service of their rendezvous found
(`contracts/account.md` section 8), without handing over a link or a code.
The invitation is kept by the home; the account service stores none and is
not told of it.

`{"t":"invite","n":"…","ts":…,"g":"…","op":"person","user":"<user id>",
"devs":["<device id>"],"name":"Kai",
"acct":{"provider":"github","handle":"kai-dev","avatar":"data:image/png;base64,…"}}`.
By an admin. `op` is `person`, `off` or `list`.

| `op` | Fields | Effect | Result |
| --- | --- | --- | --- |
| `person` | `user`, `devs`, `name`, `acct` | the home stores an invitation of that person to `g`, whose id is `n`, made by that admin, with `expires` = its clock + 7 days (`contracts/storage.md` section 2, `invited`). An open invitation of the same person to `g` ends | `expires` |
| `off` | `id` | the invitation `id` ends; with none of that id, nothing changes | — |
| `list` | — | nothing | `invites`: the open invitations by person of `g`, oldest first, each `{"id","user","name","acct","by","expires"}` with `by` the admin's member id; `[]` when there is none |

- `user` is a device id (the id of a person). `devs` holds 1 to 16
  device ids: the invited person's browsers, as the lookup gave them,
  the first 16. `name` is 1 to 64 characters. `acct` is the object of
  `contracts/rows.md` section 2, with the same checks. Anything else is
  `bad_request`. The home cannot check that the account is that person's
  or that the devices are: it trusts the admin, who trusts the account
  service (`risks.md`).
- `conflict` when the person is a member of `g`, or when `g` already has
  12 open invitations by person and none of them is this person's: the
  answer to `list` must fit a `ctl` message. `conflict` too when the home
  holds the person's device log, as it does while they are a member of
  another group homed here (2.4, point 3): such a person is added with
  `member add_person` (2.5), and an invitation would admit nobody.
- An invitation is **open** from `person` until it **ends**: the person
  becomes a member of `g` by any path, a `join` on it, a code, a link or
  `member add_person`; the person is removed from `g` (2.4); `off`; a
  later `person` for the same person; the home's clock reaches `expires`;
  the group moves
  (`contracts/step-2/export.md` section 3). Ending deletes the stored
  entry and closes the joining connections it admitted whose person is
  not a member.
- The receipt of `person` holds `expires`, so a repeat is answered as the
  first time. The receipt of `list` records that it succeeded, never the
  list: a repeat is answered `ok` with no field and the client sends a new
  `list`, as for `code show` (2.6).

**What the home does while an invitation is open.**

1. It accepts signalling from each device in `devs`
   (`contracts/envelope.md` section 3, check 2) and serves it as a joining
   peer of `g` (section 5). A device that watches a terminal on this node
   (`contracts/step-2/watch-team.md`) keeps the connection that watching
   gives it; that person joins by a link or a code.
2. It keeps those devices on the watch list of each rendezvous it is
   connected to (`contracts/rendezvous.md` 2.2). The list holds 64 keys,
   and a longer one closes the connection: the node lists the devices of
   its open invitations, the newest invitation first, and cuts the list
   at 64. A device beyond that is told nothing until an invitation ahead
   of it ends.
3. Each time the service says such a device is connected (`presence` with
   `on: true`, also the one that answers the `watch`), the home sends it,
   in a `to` frame, the signed payload

```json
{"t":"invited","n":"…","ts":…,"g":"<group id>","to":"<device id>",
 "id":"<invitation id>","name":"Website","by":"owner","expires":1764204800000}
```

   `name` is the group's name and `by` the name the admin has in the
   group. It is sent again at every later connection of that device while
   the invitation is open.

**What the invited device does.** A browser reads an `invited` payload
from any signer, after the checks of `contracts/envelope.md` section 3
other than check 2, and shows the card: who invites, to which group, until
when. The home is the signer `k`. It shows one card per `id`, and none for
a group it already reads.

- **Accept**: the browser sends a signed `offer` to `k` on the signalling
  path the payload came by and goes on as section 4.2 says.
- **Ignore**: the browser remembers `id` with its `expires`
  (`contracts/storage.md` section 5), drops it once expired, and shows that
  card no more.
  Nothing is sent: the invitation stays open on the home until it ends.

The card says only what the signer wrote. Anyone who knows a device id can
send such a payload; accepting one is what opening an invitation link is,
and the person joins only the group whose home they then reach.

### 2.8 `member set` with `acct`

`{"t":"member","n":"…","ts":…,"g":"…","op":"set","id":"<member id>",
"acct":{"provider":"github","handle":"kai-dev","avatar":"data:image/jpeg;base64,…"}}`.
By the person of the row `id`, and nobody else: else `forbidden`. `acct`
is the object of `contracts/rows.md` section 2 and replaces the one on the
row. A `set` on a person's row carries `role` or `acct`, not both: else
`bad_request`.

The home checks the form and nothing more: `provider` is `google` or
`github`; `handle`, when there, is 1 to 64 characters; `avatar`, when
there, begins with `data:image/png;base64,` or `data:image/jpeg;base64,`
and is at most 4,096 characters. Else `bad_request`. It does not check
that the account exists or is that person's: the members of a group trust
each other, and what the row shows is what that person's own device signed
(`risks.md`).

A browser that is signed in sends it to the home of each of its groups
when it joins the group and when its account's provider, login or image
is not what its own row shows.

## 3. The invitation is not a device pairing

Section 6 of `contracts/envelope.md` enrols a device into a person: roles
`a` and `b`, an `add` entry, adoption. An invitation uses the same secret,
room, `pair` messages and `mac`, unchanged, and must never have that
effect:

1. **A secret has one purpose**, fixed by the device that created it:
   pairing, invitation or code. The home remembers which, and handles a peer
   on an invitation or a code as a **joining peer**.
2. **No log entry, no adoption.** The home writes no `add` entry for a
   joining peer and sends it no log before it is a member. A browser that
   opened a `#join=` link adopts nobody. Both logs stay as they were; the
   joiner's person becomes a member, with all its devices.
3. **A code is the one secret used more than once.** While it is open the
   home accepts a `pair` message under it from any number of devices, each
   for 10 minutes from its own message.
4. **An invitation by person has no secret and no room.** The home knows
   the devices it admits from the invitation itself (2.7). Point 2 holds
   for it as for a link.

## 4. Flow: joining

Actors: A, an admin; H, the home; P, the person joining; B, P's browser;
RV, the rendezvous service.

1. A opens "invite" and A's browser sends `invite` to H. The dialog shows
   the link and its countdown.
2. A gives the link to P by a private channel. Who holds the link can join.
3. B opens the link. B must belong to a person: a browser without one
   shows onboarding (`flows/pairing.md` A) and does not join.
4. B reads the three parts and contacts nobody unless `join` is a secret
   as section 6 reads a typed one, `g` is an id and `home` is a device id.
5. B authenticates to RV and joins the room. RV sends `joined` to both. H
   and B exchange `pair` messages as in a pairing (section 3).
6. B sends a signed `offer` to H; ICE runs (`flows/connect.md`); `ctl` opens.
   B sends `hello`; the `welcome` has `groups: []` and `owner: false`.
7. B sends its person's whole log in `devlog` frames. H judges the
   entries by the rules of the log and keeps the result in memory for
   this connection. H sends no log.
8. B sends `join` with the name P chose. H handles it (2.2).
9. On `ok`, B adds H to its list of group homes with the signalling URLs
   it reached H on (`contracts/storage.md` section 5), sends `home.add`
   (section 7) to each of P's nodes it is connected to, reads the `groups`
   push and sends `sync`. A new member reads the whole history H holds.
10. P joins AIs as in step 1: B sends `host.join` with `home` = H to one
    of P's nodes. That node connects to H, and H accepts its signalling
    because the node is a valid device of a member.

Failure at any step is shown with the step and the reason. B closes the
connection; the invitation stays open until its time is reached.

### 4.1 Joining by code

1. A sends `code new`, or reads the open code with `code show`, and gives
   the code to people by a private channel. Who holds the code can join
   while it is open.
2. P opens "Join a group" in the web client P uses and types the code and
   the name P takes. B must belong to a person (step 3).
3. B contacts nobody unless the text is a valid 28-character invitation
   code (16-character secret plus 12-hex-digit home fingerprint). B joins
   the room of the secret on every signalling path it has: its own
   rendezvous and the addresses its nodes gave in `welcome`.
4. On a path where H hosts the room, RV answers `joined` and H's `pair`
   message, and passes B's to H. B accepts a message of role `a` and kind
   `node` whose `k` matches the home fingerprint carried in the code and
   whose `mac` verifies under the secret; its `k` is the home.
5. Steps 6 to 10 follow, with two differences: B reads the group id from
   `join` in the `welcome` (`contracts/datachannel.md` section 3), and B
   stores H with the signalling URL on which the room answered.

While nothing answers, B waits, for at most 10 minutes, and says that the
code may be wrong or ended, or the group's computer off. Up to two
devices that wait in the room get H's message when H comes; a third was
answered `full` and tries again.

### 4.2 Joining by an invitation by person

Actors as above, with AS, the account part of RV.

1. A opens "invite", types P's Google address or GitHub login, and A's
   browser asks AS (`contracts/account.md` section 8). Nobody found: the
   dialog says to use a link or a code.
2. A sees P's name and image and confirms. A's browser fetches the image,
   makes it a data URI, and sends `invite` with `op` `person` to H.
3. H stores the invitation, watches P's devices and sends `invited` to
   those that are connected, and to the others when they connect (2.7).
4. B shows the card. P accepts and chooses a name, which B proposes from
   P's account.
5. B sends a signed `offer` to H; H accepts it because the invitation
   names B. `ctl` opens. B sends `hello`; the `welcome` has `groups: []`,
   `owner: false`, and `join` with the group of an open invitation that
   names B. B takes the group from the card, not from `join`.
6. Steps 7 to 10 of section 4 follow. At step 8 H also checks that the
   log B presented is the invited person's (2.2). At step 9 B stores H
   with the signalling URL the `invited` payload came by. When a second
   browser of the same person accepts after another device already joined
   and the home's `welcome` already lists that group for this device, B
   skips `join`, treats the invitation as accepted, and drops the card.

While nothing answers, B waits for at most 30 seconds and then reports
that the invitation may have been withdrawn or the home is offline; the
person may cancel while it waits.

A lists what is waiting with `invite` `op` `list` and withdraws one with
`op` `off`.

## 5. What a node accepts from a joining peer and from a member

Two rows of `contracts/datachannel.md` section 8 in step 2:

| Peer is | Accepted |
| --- | --- |
| a joining peer: a device that passed the exchange of section 3, or that an open invitation by person names (2.7), and whose person is not a member | `hello`; `devlog` for one person's log; `cmd` with a `join` payload for the group of its invitation or code. Every other request is answered `forbidden`. No `sync`, no `fetch`, no host surface |
| a device of another member of a group homed here | home surface for that group; `devlog` |

- A joining connection whose person is no member is closed when the
  invitation's time is reached; on a code, 10 minutes after its device's
  `pair` message, or when the code ends; on an invitation by person, when
  it ends.
- **A device named by an invitation by person** may start a connection to
  the home without any exchange in a room: the home accepts its signed
  `offer` while the invitation is open. It is a joining peer of the
  invitation's group, and a `join` for another group is `forbidden` unless
  another open invitation names it there.
- **A person added with `member add_person`** (2.5) has no joining
  connection. Their devices are those of the second row already, through
  another group homed here: the group they were added to is one more that
  the home serves them, from the `groups` push on.
- **Device logs with several people.** After `welcome` a home sends a
  peer the logs of the people in the groups that peer may read, and no
  other. It applies a `devlog` frame only for a person whose log it
  stores (its owner, the members of its groups) or, on a joining
  connection, for the log being presented; other frames are dropped. A
  member's device sends its own person's new entries to every home it is
  connected to, as in step 1, and the home writes each accepted entry as
  a `device` row in every group of that person. Two entries for one
  version are judged as in step 1: the first accepted wins.
- A device that a member's log revokes is closed and refused as in
  `flows/pairing.md` D.

## 6. `system` codes

Two rows for the table of `contracts/messages.md` 2.11, both written by
the home:

| `code` | Always present | Optional |
| --- | --- | --- |
| `member_joined` | `member` (the new row), `by` (the admin who invited, by link or by person, who made the code, or who added the person with `member add_person`) | — |
| `member_removed` | `user`, `name` (of the removed row, which is gone) | `by`, the member who removed them; absent when the person left |

A role change writes no message: the row shows it.

## 7. Points the owner settled (2026-11-20)

1. **Lifetime of an invitation**: 10 minutes, as a pairing secret, in a
   room that lives 15 (`contracts/rendezvous.md` 2.2). Nothing is stored.
2. **The person's other devices** learn the group from P's nodes before any
   AI of P joins. Host command `home.add` (`contracts/commands.md` section
   2), fields `g`, `home` (device id), `name`, `addrs` (the signalling URLs B
   reached H on): the node adds the entry to `host.info.homes`
   (`contracts/datachannel.md` section 7), the groups whose home this node
   knows, each entry with `home`; it keeps such entries across restarts in
   the `setting` key `homes`, and `addrs` as addresses of `home`. The node
   connects to each home in `host.info.homes`, as a device of a member
   (`contracts/datachannel.md` section 8, third row), reads the group with
   `state_only`, and keeps the connection. B sends `home.add` for a group
   homed on another person's node that a node of P does not list, when it
   connects to that node and when the group appears, once per connection.
   When the node has an AI in that group, `home.add` replaces the home it
   connects to for it (`contracts/step-2/export.md` section 4). P-4a froze
   `home.add` and T2-1b built it; T2-7 added the connections (decided
   2026-11-22).
3. **One web client origin.** A stated limit: a browser is a device per
   origin, and the link opens the web client of the home's rendezvous. A
   person on another origin first adds a browser there
   (`flows/pairing.md` C). With the official service it does not arise.
4. **A person with no node cannot join.** A stated limit: step 3 of the
   flow refuses a browser that belongs to nobody. An identity in one
   browser profile alone would be lost with it (`risks.md` K-20).
5. **Who sets roles**: the owner alone (section 1), so that admins cannot
   promote or demote each other.
6. **Limits of a code** (2026-11-27): 24 hours unless the admin chooses 1
   hour or 7 days; never more than 7 days. A code is not extended: `new`
   replaces it. One node hosts 16 codes on one rendezvous; one more is not
   hosted there (`contracts/rendezvous.md` 2.2).
7. **Same rendezvous, of this version.** A code finds the home only on a
   rendezvous that the home and the joiner's browser or nodes both use, and
   that says `hosts`. Otherwise the person is invited by link (point
   3).
8. **Who holds a code.** Everyone who joined by it knows it and can pass it
   on while it is open. A holder who hosts the room on a rendezvous before the
   home does can still occupy that room slot while staying connected, but can
   no longer impersonate the home to code joiners: the shared code appends
   the home's 12-hex-digit fingerprint (`contracts/envelope.md` section 2),
   and a joining client rejects any `pair` card whose device id does not
   match that fingerprint.

9. **Limits of an invitation by person** (2026-12-04): 7 days, not
   extended; one per person and group, 12 open ones per group, 16 devices
   each. It names the browsers the person had when it was made: a browser
   added later is not told and not admitted, and the admin invites again.
   It reaches the person only through a rendezvous that the home and that
   browser both use, which is the one whose account service found the
   person.

## 8. Where this goes after step 1

| Part | Folded into |
| --- | --- |
| sections 1 and 2; section 7, point 2 | `contracts/commands.md` 1.2 (`add_person` is in its table), a section for `invite`, `join` and `code`, and section 2 (`home.add`); the link of `invite` among the results that live only in memory ("Once only"; `contracts/storage.md` section 2, `receipt`); `contracts/storage.md` section 2, `setting` key `homes` |
| section 3 | `contracts/envelope.md` section 3 (check 2: a joining peer) and section 6 |
| section 4 | a new `flows/joining.md` |
| section 5; section 7, point 2 | `contracts/datachannel.md` sections 3.1, 7 (`homes`: the groups whose home the node knows, each entry with `home`) and 8 |
| section 6 | `contracts/messages.md` 2.11 |

Unit P-4a freezes the wire shapes: the payloads of `invite` (with its
result) and `join`, `member set` with `role`, the two `system` bodies,
`home.add` and `home` in `host.info.homes` (section 7). Unit P-8 freezes
`member add_person` (`contracts/conventions.md` section 5).

`[unverified]` Nothing here was run. That one rendezvous connection holds
several rooms was read in the code of the service, not tested.
