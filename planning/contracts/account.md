# Contract: accounts

A rendezvous service can keep accounts: a person signs in with Google or
GitHub, and the service remembers which person, in the sense of
`contracts/envelope.md` section 4, that account belongs to. This file is the
whole contract of that part: how it is turned on, its HTTP requests, what it
does with the frames of `contracts/rendezvous.md` 2.4, what a device signs
for it, what it stores, and the seam between the service and its database.

Decision:
[`2026-12-03-accounts-google-github.md`](../../docs/decisions/implemented/feature/2026-12-03-accounts-google-github.md).

## 1. What an account is

**The account is convenience; keys are authority.**

- An account does three things. It lets a new browser find the person it
  should belong to (section 6); it gives a person a name and an image that
  others see (`contracts/rows.md` section 2); and it lets an admin invite a
  person by their Google address or GitHub login
  (`contracts/step-2/people.md` 2.7).
- An account gives no authority. Who may operate a computer is decided by
  device keys and the signed device log, as before: a device becomes a
  person's device only by an `add` entry that a valid device of that person
  signed. The service holds no device key and can sign no entry.
- The service stores accounts, the binding of an account to a person, a
  copy of that person's device log, and when each of its devices was last
  connected (section 9). It stores no group, message, task, note or code.
- A person is bound to at most one account, and an account to at most one
  person. One account may have a Google and a GitHub sign-in.
- Accounts are per service. The accounts of a self-hosted service and those
  of the official one know nothing of each other.

**On or off.** A service has accounts only when its operator configured at
least one provider (section 2). Without them every path of this file
answers 404, `ready` carries no `acct`, no database file is made, and the
service behaves as `contracts/rendezvous.md` describes it without this file.
The web client asks `GET /auth/providers` when it starts and shows nothing
about accounts on a 404.

**Signing in is required where accounts are on.** The web client lets a
person past its sign-in page only when `acct.me` answers `in` (section 4),
and the service gives relay credentials only to a signed-in connection or
to a device of a bound person (`contracts/rendezvous.md` section 3).
Signalling and pairing rooms stay open to every device, so that a first
computer can be paired. An operator who wants no sign-in configures no
provider.

## 2. Turning accounts on

```
solodawn rendezvous --domain rv.example --turn-domain turn.rv.example \
  --accounts /var/lib/solodawn/accounts.db --oauth /etc/solodawn/oauth.json
```

- `--accounts <file>` is the SQLite database of section 9, created when it
  is missing. The service creates and keeps `<file>` owner-only (mode
  `0600` on Unix, an owner-only DACL on Windows), regardless of the process
  umask; SQLite copies that mode to `<file>-wal` and `<file>-shm` on Unix.
  `--oauth <file>` is the provider configuration. One without
  the other is a usage error. A node's own handler has neither.
- The provider configuration is read once, at start:

```json
{"google":{"client_id":"…","client_secret":"…"},
 "github":{"client_id":"…","client_secret":"…"}}
```

- A provider is **on** when its `client_id` and `client_secret` are both
  not empty. A file that is missing, or in which no provider is on, leaves
  accounts off, and `--accounts` then creates no file.
- A provider entry may also give `auth_url`, `token_url` and `user_url`,
  which replace that provider's own addresses below. The tests set them to
  a stand-in provider that answers in the provider's shapes.
- The service asks the token address for JSON: it sends
  `Accept: application/json`, without which GitHub answers a form. A
  stand-in provider answers JSON at both token addresses.

| | Google | GitHub |
| --- | --- | --- |
| authorize | `https://accounts.google.com/o/oauth2/v2/auth` | `https://github.com/login/oauth/authorize` |
| token | `https://oauth2.googleapis.com/token` | `https://github.com/login/oauth/access_token` |
| user | `https://openidconnect.googleapis.com/v1/userinfo` | `https://api.github.com/user` |
| scope | `openid email profile` | none: the public profile |

- **Origin.** With `--domain` the service's origin is `https://<domain>`.
  With `--listen` alone (plain HTTP, as in tests) it is `http://` and the
  `Host` of the request. The address a provider sends the person back to is
  `<origin>/auth/<provider>/callback`, and the operator registers exactly
  that address with the provider. For the official service:
  `https://app.solodawn.ai/auth/google/callback` and
  `https://app.solodawn.ai/auth/github/callback`.

## 3. Signing in at a provider

`<provider>` is `google` or `github`; any other, and one that is not on, is
404.

| Request | Does |
| --- | --- |
| `GET /auth/providers` | `{"providers":["google","github"]}`: the providers that are on, in that order |
| `GET /auth/<provider>/start` | makes a `state` and sends the browser to the provider's authorize address with `client_id`, `redirect_uri`, `response_type=code`, `state` and the scope |
| `GET /auth/<provider>/start?link=1` | the same, to add this provider to the account of the live session; without a live session it fails as a callback does |
| `GET /auth/<provider>/callback` | finishes the sign-in (below) and redirects |
| `POST /auth/logout` | deletes the session of the request's cookie and clears the cookie; 204, also without a session |

**State.** `state` is 16 random bytes in base64url. The service remembers,
for 10 minutes and in memory, the provider it was made for, whether it is a
link and, for a link, the account of the session that started it. The
browser gets it in a cookie of 10 minutes: over HTTPS
`__Host-solodawn-state` with `Secure; HttpOnly; SameSite=Lax; Path=/`, over
plain HTTP `solodawn-state` without `Secure`, for the reason the session
cookie below has two names. A callback is accepted when its `state`
parameter equals that cookie, is remembered for this provider and was not
used before; for a link, the request must also carry a live session of the
remembered account. The service remembers at most 4,096 states at a time:
while it holds that many, a start makes none and fails as a callback does.

**Callback.** In this order:

1. The service exchanges `code` for an access token at the token address,
   and reads the user address once with it. The token is then dropped: it
   is never stored and never logged.
2. It reads the identity:

| | Google | GitHub |
| --- | --- | --- |
| subject | `sub` | `id`, in decimal |
| name | `name` | `name`, or `login` when that is empty |
| handle | `email` in lower case when `email_verified` is true, otherwise empty | `login` |
| image | `picture` | `avatar_url` |

3. It fetches the image once, in its 64-pixel size (`s=64` added to
   GitHub's address; the size suffix of Google's replaced by `=s64-c`
   `[unverified]`), over HTTPS, only from a host under
   `googleusercontent.com` or from `avatars.githubusercontent.com` (and
   from the host of a configured `user_url`), following no redirect, for at
   most 5 seconds and 64 KiB. It keeps the bytes when they are a PNG or a
   JPEG. Anything else leaves the account without an image and fails
   nothing.
4. Without a link: the identity (provider, subject) that has an account
   signs in to it; one that has none gets a new account with a random id.
   With a link, the remembered account must have no identity of this
   provider yet: else the link is refused. An identity that no account
   has is added to it. An identity that sits in another account moves to
   it only when that other account is bound to nobody: finishing this
   provider's sign-in proves control of the identity, and an account
   without a person has nothing else to lose. An account left without any
   identity by the move is deleted, with its sessions. An identity whose
   account is bound to a person is refused and stays where it is: nothing
   merges two people's accounts.
5. The identity's handle becomes what the provider just said. A GitHub
   login is held by one identity: when another identity held it, compared
   without case, that one's handle becomes empty. Without a link the
   account's name and image also become what the provider just said; a
   link leaves them as they are.
6. Without a link the service opens a session and sets its cookie; a
   session the request carried is deleted. A link keeps the session.
7. It answers `302` to `/#/onboarding`. Every failure of this list, a
   refused state, and a person who declined at the provider answer `302` to
   `/?auth=failed#/onboarding`. The service redirects nowhere else. For how
   the browser routes an already-paired device after the callback, see
   `flows/pairing.md` section E.

**Session.** A session is 32 random bytes, sent as base64url in a cookie
and stored as their SHA-256. It lasts 30 days from the sign-in. Over HTTPS
the cookie is `__Host-solodawn` with `Secure; HttpOnly; SameSite=Lax;
Path=/`; over plain HTTP it is `solodawn` without `Secure`, because a
browser takes a `__Host-` cookie only with `Secure`. A request has a **live
session** when its cookie names a stored session that has not ended.

**One session, one device.** The first signed request (section 4) under a
session pins the session to the device that signed it. A signed request
under that session by any other device is 401.

## 4. Signed requests

| Request | Payload | Answer |
| --- | --- | --- |
| `POST /api/me` | `acct.me` | 200, state |
| `POST /api/bind` | `acct.bind`, with `entries` | 200, state |
| `POST /api/login` | `acct.login` | 200, `{"id":"…","deadline":…}` (section 6) |
| `POST /api/login/deny` | `acct.deny` | 204 (section 6) |

The body is JSON of at most 64 KiB, for `/api/bind` 1 MiB:

```json
{"env":{"p":"{\"t\":\"acct.me\",\"n\":\"…\",\"ts\":1763600000000,\"user\":\"<user id>\"}",
        "k":"<device id>","s":"<signature>"}}
```

`env` is a signed envelope (`contracts/envelope.md` section 3). Every
payload has `t`, `n` and `ts`, and neither `g` nor `to`. The service
checks, in this order, and answers the first failure:

1. a live session: else 401 `unauthorized`;
2. the body and the payload are read as `contracts/conventions.md` section
   2 says, and `t` is the type of the request: else 400 `bad_request`;
3. the signature (check 1 of `contracts/envelope.md` section 3): else 400
   `bad_sig`;
4. `ts` is at most two minutes from the service's clock: else 400 `stale`;
5. the session is pinned to no other device (section 3): else 401
   `unauthorized`.

So a browser that signed out of the account can send none of these, the
refusal of a login request included, although it keeps its key and stays a
valid device (section 7).

No receipt is kept: each request says what should be true and may be
repeated. Every error of this file, signed or not, has the body
`{"err":{"code":"…","msg":"…"}}`, with `msg` an English sentence for logs.
The other codes are 403 `forbidden`, 404 `not_found` and 409 `conflict`.

### 4.1 `acct.me`

`{"t":"acct.me","n":"…","ts":…,"user":"<user id>"}`. `user` is the person
the signing device belongs to; a device that belongs to nobody leaves it
out. The answer says where that device stands:

```json
{"kind":"in",
 "account":{"id":"<account id>","name":"Lin Zhou",
            "logins":[{"provider":"google","handle":"linzhou@example.com"},
                      {"provider":"github","handle":"linzhou-dev"}],
            "avatar":"/api/avatar/<account id>"},
 "user":"<user id>",
 "entries":[{"p":"…","k":"…","s":"…"}],
 "devices":[{"dev":"<device id>","online":true,"seen":1763600000000}]}
```

| The account is | And | `kind` |
| --- | --- | --- |
| bound to nobody | the payload has no `user` | `new` |
| bound to nobody | the payload has `user` | `bind` |
| bound to P | the signer is valid at the end of the copy of P's log | `in` |
| bound to P | it is not, and the payload has a `user` that is not P | `conflict` |
| bound to P | otherwise | `pending` |

One case has no kind: the account is bound to nobody and the payload's
`user` is bound to another account. The answer is 409 `conflict`, and its
`msg` says that these devices belong to another account; a bind would be
refused for the same reason (4.2, point 3).

| Field | Meaning |
| --- | --- |
| `account.id` | a random id |
| `account.logins` | one entry per identity; `handle` is the address at Google, the login at GitHub, empty when the provider gave none |
| `account.avatar` | optional: the path of the stored image (section 8) |
| `user` | optional: P, while the account is bound |
| `entries` | the service's copy of P's log, from entry 1; `[]` while the account is bound to nobody |
| `devices` | one entry per device that is valid at the end of the copy, in the order of the entries that made them valid; `seen` is optional, absent for a device that never connected to this service |

The kind, the name and the fingerprint of a device are read from
`entries`. The system of a computer is in neither: a client shows it for
its owner's own nodes, from `host.info`.

`entries` and `devices` are there for `conflict` and `pending` too: a
device that is not yet confirmed sees the person's computers and whether
they are connected, and nothing else, because the service knows nothing
else.

A client whose owner is `user` applies `entries` to the log it stores, by
the rules of the log. A client that gets `pending` while its owner is
`user` sends its log in a `devlog` frame (section 5) and asks again, once;
it does not ask to be added. A second `pending` stands: a log that forked
from the copy (`risks.md` K-4) would otherwise be sent for ever.

### 4.2 `acct.bind`

`{"t":"acct.bind","n":"…","ts":…,"account":"<account id>","user":"<user id>","replace":false}`,
with the person's whole log beside the envelope: `{"env":{…},"entries":[…]}`.

The service accepts it when all of this holds:

1. `account` is the account of the session: else 403.
2. `entries` is a valid log of `user` from entry 1
   (`contracts/envelope.md` section 4), and the signer is valid at its end:
   else 403.
3. `user` is bound to no other account: else 409.
4. The account is bound to nobody; or to `user`; or to another person and
   `replace` is true: else 409.

Then, in one transaction:

- **The account was bound to nobody.** The binding is stored with this
  envelope, the signed claim, and `entries` becomes the copy.
- **The account is bound to `user`.** `replace` is not read. The copy must
  be the beginning of `entries`: at every version it holds, the same `k`,
  `s` and `p`. Else 409, and nothing changes. The entries after it are
  appended one by one as section 5 appends any entry.
- **The account is bound to another person and `replace` is true.** That
  person's copy and what was kept of their devices are deleted; the
  binding moves to `user` and `entries` becomes the copy. The other
  person's devices keep their keys and their log: their next `acct.me`
  answers `conflict`.

The answer is the state `acct.me` would now answer. Three screens use this
one request: binding an account to the devices a browser already has;
moving it to them; and starting again, where a browser that belongs to
nobody first writes entry 1 of a new log for itself.

A new person does the same: a browser that got `new` writes entry 1 for
itself and binds, and its first computer is then added as
`flows/pairing.md` B adds one.

## 5. The copy of the device log

The service keeps, for each bound person, a copy of their device log, made
of the entries their devices sent it. It verifies every entry and writes
none.

The frames are in `contracts/rendezvous.md` 2.4. A **connection of P** is
an authenticated signalling connection whose latest `acct` frame names
`user` P, and whose device is valid at the end of the copy of P's log.
Naming a person gives nothing by itself: any person can sign an `add` of
any device key into their own log, so the service sends a person's frames
only where the device itself says that person is its owner, and the
device's place in a log decides nothing about what it is shown.

**After `acct`.** To a connection of P the service sends the whole copy in
`devlog` frames, and the `login` frame of an open login request of P's
account (section 6). Neither depends on a session: a device that is signed
out of the account gets both, and keeps its log current from the first. To
any other connection it sends the `login.done` of the last login request of
its device, when that request was answered and its deadline has not passed
(section 6). A device sends `acct` after every `ready` that says
`acct`, and again when its owner changes. After each `acct` a device sends
its owner's whole log in `devlog` frames, and from then on every entry of
that log that it writes or accepts. A node sends its owner's log, not the
logs of the members of its groups.

**An entry arrives** in a `devlog` frame, on any connection that sent
`acct`. Who sent it does not matter: an entry carries its own signature.

1. A frame for a `user` that no account is bound to is dropped.
2. Each entry is judged against the copy by `contracts/envelope.md`
   section 4, with the code that judges a log everywhere
   (`internal/identity`). An accepted entry is appended; a refused or
   already held one changes nothing. So the service too refuses the
   `revoke` of the last valid device.
3. The appended entries go, in `devlog` frames, to every connection of P
   but the sender's, and to every connection that was one before them: a
   device that an entry revokes gets that entry.
4. For a `revoke`, the service then deletes the sessions of P's account
   that are pinned to the revoked device, and closes its connection of P.
   A session of another account stays: anyone can write a device into a
   log of their own and revoke it there.
5. When the device of an open login request of P's account is now valid,
   the request ends with `login.done` (section 6).

**What a device does with a `devlog` frame from the service.** A browser
applies it to the log of its owner and drops a frame for any other person.
A node applies it to a log it already keeps, its owner's and those of the
members of groups homed on it, and never starts a log from it. An accepted
entry is passed on as any accepted entry is (`contracts/envelope.md`
section 4), which is how a computer the confirming browser is not
connected to learns of a new device at once.

**Last connected.** When a device that is valid in a copy authenticates,
and when that connection ends, the service stores the time. `online` in
`devices` is whether such a connection is open now.

## 6. Adding a device by signing in

The steps, with their actors, are `flows/pairing.md` E. The parts:

**The request.** `POST /api/login` with
`{"t":"acct.login","n":"…","ts":…,"device":"tablet","browser":"Firefox","zone":"Asia/Bangkok"}`.
`device`, `browser` and `zone` are what the device says of itself, each at
most 64 characters: its kind of machine, its browser and its IANA time
zone. The service checks none of them, and a card that shows them says so.
The request is accepted when the account is bound and the signer is not
valid at the end of the copy: else 409.

- The service makes a login request: a random `id`, the signer as its
  device, `at` its own clock, and `deadline` = `at` + 10 minutes. It
  answers `{"id":"…","deadline":…}`.
- An account has one open request: a new one replaces the one before.
  Requests live in memory. At `deadline` the request is deleted and nothing
  is sent: the asking device counts the time itself.
- The service sends `login` to every connection of P, P being the person
  the account is bound to, and to each connection of P that says `acct`
  while the request is open:

```json
{"t":"login","id":"<request id>","user":"<P>","k":"<asking device id>",
 "device":"tablet","browser":"Firefox","zone":"Asia/Bangkok","at":1763600000000}
```

**The number.** Both sides compute it; the service does not take part:

```
number = 10 + (the first two bytes of
               SHA-256("solodawn/login/1\n" + id + "\n" + k),
               as a big-endian integer) mod 90
```

`id` and `k` are the texts of the frame. For the examples
(`rv-login.json`: `id` `WFMR02B3EruQAnjuP8MuJQ`, `k`
`2H5NpJyzmrQLkNIOU13J0n5GenM0QQediRzuCMk98-o`) the number is 21. The
asking device shows the number and its own fingerprint.

**On a device of the person.** A device acts on a `login` frame only when
its `user` is the device's own owner; any other it drops. A browser shows
the card only while it is signed in to that account, which is when its
last `acct.me` answered `in`: a browser that signed out of the account
drops the frame, because its refusal would be answered 401, and goes on
applying `devlog` frames as before. A signed-in browser shows the card: the fingerprint of `k`, the three things the asking device
said of itself, marked as self-reported, the time, and three numbers: the
one above and two others it draws itself, different from it and from each
other, between 10 and 99, in an order it shuffles. A node shows nothing and reminds its owner's offline subscribed browsers
with a `login` reminder (`contracts/commands.md` 1.7), at most once per
request id while the request can be open (about 10 minutes). The reminder
names the lowest-id group of this home whose members include P and never
carries the asking device's self-reported `device`, `browser`, `zone`, key
or request id; a node that is home to no group with P as a member, or holds
no subscription of P, sends nothing.

- The person picks the right number: this browser appends an `add` entry
  to its owner's log, `dev` = `k`, `kind` `browser`, `name` = `device`,
  ` · ` and `browser`. It is the entry of `flows/pairing.md` C, step 4,
  and travels as every entry does: to the nodes and homes the browser is
  connected to, and to the service in a `devlog` frame.
- The person picks another number, or "not me": `POST /api/login/deny`
  with `{"t":"acct.deny","n":"…","ts":…,"id":"<request id>"}`. The service
  accepts it, under a live session like every signed request, when `id` is
  the open request of the session's account and the signer is valid at the
  end of the copy of that account's person: else 404 for an unknown `id`,
  403 otherwise. It deletes the request and sends the asking device
  `{"t":"login.done","id":"…","ok":false}`.

**The end.** When the copy holds the asking device as valid (section 5,
point 5), the service deletes the request and sends the asking device
`{"t":"login.done","id":"…","ok":true}`. The asking device then sends
`acct.me` and adopts the person as `contracts/envelope.md` section 6 says
("by account"). It also sends `acct.me` whenever its connection to the
service comes back while it waits.

**The end is said again.** The service cannot know that the asking device
read a `login.done`: the device may not have sent `acct` yet, or the
connection may be one that its page has already left. The `acct.me` that
the device sends beside its `acct` does not make up for it: it travels on
another connection and may be answered before the end, and it never tells a
refusal. So the service keeps how a request ended, in memory and until the
request's deadline, and sends that `login.done` after every `acct` of the
asking device that does not name the person as its owner. A new request of
the same device replaces it. The device takes a `login.done` only for the
request it is waiting on, so one that it has read already changes nothing.

**What the number is for, and what it is not.** It stops a person from
confirming, out of habit, a sign-in that somebody else started: without
the asking device's screen they cannot know the number. It does not bind
the service: the service chooses `id`, and can find in about 90 tries an
`id` that gives any number for a key of its choice. Against a service that
swaps the asking device's key, the defence is the fingerprint, which both
screens show (`risks.md`).

## 7. Removing a device, signing out

Nothing here is a request of its own: a device leaves a person by a signed
`revoke` (`flows/pairing.md` D), and the service follows the log.

- **Remove a device.** A browser of the person appends a `revoke`, sends
  it to the person's nodes and homes, and to the service in a `devlog`
  frame. The service appends it, passes it on, also to the revoked device,
  deletes that device's sessions and closes its connection (section 5).
- **The last valid device** is never revoked: the log refuses the entry
  (`contracts/envelope.md` section 4, rule 6), in the browser, on every
  node and in the service alike.
- **Sign out.** `POST /auth/logout`. The browser keeps its key and stays a
  valid device: it can still operate the person's computers, and the
  dialog says so.
- **Sign out and remove this device.** The browser appends a `revoke` of
  itself, sends it as above, then calls `/auth/logout`, then deletes its
  key, its owner and its log.
- **A browser that finds itself revoked**, by an entry of its owner's log
  from any peer or from `acct.me`, deletes its key, its owner and its log,
  and starts again as a new device: a revoked key is never added again, so
  it could not come back with the old one.

## 8. Finding a person; images

`POST /api/lookup` with `{"provider":"github","handle":"kai-dev"}`, by a
request with a live session; not signed. `handle` is matched whole: a
Google address in lower case against a verified address; a GitHub login
without regard to case. It answers 404 when no identity matches or the
account is bound to nobody, and otherwise:

```json
{"user":"<user id>","devs":["<device id>"],"name":"Kai",
 "provider":"github","handle":"kai-dev","avatar":"/api/avatar/<account id>"}
```

| Field | Meaning |
| --- | --- |
| `user` | the person the account is bound to |
| `devs` | that person's valid browsers, the one last connected first |
| `handle` | optional: the GitHub login as GitHub spells it. Left out for Google: the asker typed the address, and nothing else carries it on |
| `avatar` | optional: the path of the stored image |

There is no search: nothing is answered for a part of a handle.

`GET /api/avatar/<account id>`, by a request with a live session, answers
the stored image with its own type, `image/png` or `image/jpeg`, and
`X-Content-Type-Options: nosniff`; 404 when the account has none.

**The image others see** never comes from this path and never from a
provider. A person's browser draws its own account's image at 64 by 64
and encodes it as JPEG, `data:image/jpeg;base64,…`, lowering the quality
step by step until the text is at most 4,096 characters; an image that
fits at no quality is not sent, and the row has none. It sends the result
to the homes of its groups in `member set`
(`contracts/step-2/people.md` 2.8); an admin's browser does the same with
the image of a person it invites (2.7). A client shows an image of a row
only when it is a data URI of the form `contracts/rows.md` section 2
gives.

## 9. What the service stores

In the file of `--accounts`, SQLite as `contracts/storage.md` uses it. As
there, the column lists are a draft and the tables are the contract.

```sql
CREATE TABLE account (
  id          TEXT PRIMARY KEY,   -- random id
  name        TEXT    NOT NULL,   -- as the provider last gave it
  avatar      BLOB,               -- the image itself, NULL without one
  avatar_type TEXT,               -- image/png | image/jpeg
  created     INTEGER NOT NULL,
  seen        INTEGER NOT NULL    -- the last sign-in
) STRICT;

CREATE TABLE identity (           -- a way to sign in to an account
  provider TEXT NOT NULL,         -- google | github
  subject  TEXT NOT NULL,         -- the provider's id of the user
  account  TEXT NOT NULL,
  handle   TEXT NOT NULL COLLATE NOCASE,  -- verified address or login; '' when none
  PRIMARY KEY (provider, subject)
) STRICT;
CREATE UNIQUE INDEX identity_by_account ON identity (account, provider);
CREATE INDEX        identity_by_handle  ON identity (provider, handle);

CREATE TABLE session (
  hash    BLOB PRIMARY KEY,       -- SHA-256 of the cookie's 32 bytes
  account TEXT    NOT NULL,
  device  TEXT,                   -- the device it is pinned to, NULL before
  expires INTEGER NOT NULL
) STRICT;

CREATE TABLE binding (
  account TEXT PRIMARY KEY,
  user    TEXT NOT NULL UNIQUE,   -- user id
  claim   TEXT NOT NULL           -- the signed acct.bind envelope, JSON
) STRICT;

CREATE TABLE copy (               -- the copy of each bound person's device log
  user TEXT    NOT NULL,
  ver  INTEGER NOT NULL,
  env  TEXT    NOT NULL,          -- the entry's envelope, JSON
  PRIMARY KEY (user, ver)
) STRICT;

CREATE TABLE copy_device (        -- the devices valid at the end of each copy
  device TEXT NOT NULL,
  user   TEXT NOT NULL,
  PRIMARY KEY (device, user)
) STRICT;

CREATE TABLE device_seen (        -- when a device of a copy was last connected
  device TEXT PRIMARY KEY,
  seen   INTEGER NOT NULL
) STRICT;
```

| Stored | Not stored |
| --- | --- |
| the account: provider and the provider's id of the user, name, handle, the image itself, when it was made and last signed in to | an access token, a refresh token, a password |
| the binding: the signed claim | groups, their names, their members, invitations |
| the copy of the bound person's device log: device ids, kinds, names, signatures | messages, tasks, notes, the board, code, folder paths |
| sessions: the hash of the cookie, the account, the pinned device | network addresses, locations |
| when each device of a copy was last connected | a history of connections |

In memory only: open login requests (10 minutes) and sign-in states (10
minutes). The number of users is the number of rows of `account`; an
operator reads it with `sqlite3`.

Losing the file loses no group and no device: everyone signs in and binds
again. An operator who turns accounts on backs the file up
(`docs/cookbook/self-hosting.md`).

## 10. The seam between the service and its database

`internal/rendezvous` holds the service and may not import
`internal/store` (`architecture.md` 8.2). It declares the interface below,
with standard types and types of `internal/proto` only; `internal/store`
implements it on the file of section 9; `internal/node` opens the file
and passes it in. The store judges no entry: `internal/store` may not
import `internal/identity`, so the service tells it which devices are
valid.

```go
// AccountStore is the database of the account service.
// A thing that is not there is the zero value, never an error.
type AccountStore interface {
	// SignIn records what a provider said of a person (section 3, steps 4
	// and 5). With link "" it returns the account of the identity, making
	// one when it has none, and sets that account's name and image. With
	// link, an account id, it puts the identity in that account and leaves
	// name and image alone: an identity no account has is added; one in an
	// account that is bound to nobody is moved, and an account the move
	// leaves without an identity is deleted with its sessions. ok is
	// false, and nothing is written, when link is set and that account has
	// another identity of the provider, or the identity is in an account
	// that is bound to a person. A handle that another identity of the
	// provider held becomes empty there.
	SignIn(who proto.AcctIdentity, link string, now int64) (account string, ok bool, err error)
	// Account is the account without Avatar; image says whether one is stored.
	Account(id string) (account proto.Account, image bool, err error)
	Avatar(id string) (image []byte, mediaType string, err error)
	// Find is the account whose identity at provider has this handle.
	Find(provider, handle string) (account string, err error)

	OpenSession(hash []byte, account string, expires int64) error
	// Session is the account of a session that has not ended, and the
	// device it is pinned to, "" before the first signed request.
	Session(hash []byte, now int64) (account, device string, err error)
	// PinSession pins a session that is pinned to no device, and only
	// such a one, in one statement. pinned is the device the session is
	// pinned to afterwards: the caller answers 401 when it is another.
	PinSession(hash []byte, device string) (pinned string, err error)
	CloseSession(hash []byte) error
	// CloseSessionsOf deletes the sessions of account that are pinned to
	// device, and no session of another account.
	CloseSessionsOf(device, account string) error

	// Bound is the person an account is bound to; AccountOf the reverse.
	Bound(account string) (user string, err error)
	AccountOf(user string) (account string, err error)
	// Bind binds account to user with the signed claim and extends the
	// copy of user as Extend does. An account that was bound to another
	// person loses that person's copy and devices. One transaction.
	Bind(account, user string, claim proto.Envelope, entries []proto.Envelope, valid []string) error
	Copy(user string) ([]proto.Envelope, error)
	// Extend appends entries, which are only the new ones, at the versions
	// that follow the end of the stored copy of user, and replaces the
	// devices of that copy by valid. One transaction.
	Extend(user string, entries []proto.Envelope, valid []string) error
	// Owners are the bound people in whose copy device is valid.
	Owners(device string) (users []string, err error)

	Seen(device string, now int64) error
	LastSeen(devices []string) (map[string]int64, error)
}
```

`proto.AcctIdentity` is the one type of this seam that is not on the wire.
A session that has ended counts as none; the store deletes ended sessions
when it opens one.

**`entries` and `valid`.** In `Bind` and `Extend`, `entries` holds only the
entries that are new: those after the last version the stored copy has,
all of them for a person who had no copy. `valid` is the complete set of
devices that are valid at the end of the log once those entries are
appended, never a difference. The store deletes every `copy_device` row of
that person and writes one per device of `valid`. Adding rows instead
would leave a revoked device in `copy_device`: `Owners` would still name
its person, and the service would go on giving it relay credentials,
counting its connection as that person's and sending it `login` and
`devlog`.

**One writer per person.** The account service serialises what it writes
for one person: from the `Copy` it judges entries against to the `Bind` or
`Extend` that stores the outcome, it lets no other request and no other
frame write that person's copy. The store does not check the length of the
copy; the primary key of `copy` refuses an entry at a version that is
held, and that failure is an error, not an outcome.

## 11. Protection at the boundary

The account paths share the listener, the TLS and the connection limits of
the service (`contracts/rendezvous.md` section 6). Beyond those, the
service validates at its boundary and nowhere else (C-8):

- a body over its limit is refused before it is read whole;
- every field is read as its contract says, and every SQL statement binds
  its values;
- `state` is checked, and a callback redirects only to the two addresses of
  section 3;
- the session cookie is `HttpOnly` and `SameSite=Lax`; an image is served
  with its stored type and `nosniff`;
- a provider's image is fetched only from the hosts of section 3.

There is no limit by number of requests. A lookup needs a live session, so
each one is made under a Google or GitHub account.

## 12. Frozen shapes

Golden files in `internal/proto/testdata/`, each with its Go type and its
schema in `web/src/lib/proto.ts` (`contracts/conventions.md` section 5):

| File | Shape |
| --- | --- |
| `acct-providers` | the answer of `GET /auth/providers` |
| `acct-request`, `acct-request-bind` | the body of a signed request, without and with `entries` |
| `acct-me`, `acct-bind`, `acct-login`, `acct-deny` | the four signed payloads |
| `acct-state`, `acct-state-new` | the answer to `acct.me` and `acct.bind` |
| `acct-login-answer` | the answer to `acct.login` |
| `acct-lookup`, `acct-person` | the body and the answer of a lookup |
| `acct-error` | an error |
| `rv-ready-acct`, `rv-acct`, `rv-login`, `rv-login-done` | `contracts/rendezvous.md` 2.1 and 2.4; the `devlog` frame is `devlog` |
| `invite-person`, `invite-off`, `invite-list`, `cmd-invites`, `invited` | `contracts/step-2/people.md` 2.7 |
| `member-set-acct`, `row-member-human-acct` | `contracts/step-2/people.md` 2.8, `contracts/rows.md` section 2 |
