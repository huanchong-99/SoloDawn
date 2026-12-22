---
description: 'The rendezvous server: signalling over WebSocket, pairing and hosted rooms, the STUN and TURN relay with its quota and limits, the standalone service with its certificates, the account service (sign-in with Google or GitHub, sessions, binding an account to a person), and the handler that nodes serve for the local web client.'
kind: reference
---

# Rendezvous

## Summary

`internal/rendezvous` routes signalling between devices that cannot yet reach each other, and
serves the web client. It never reads a payload it forwards. Two things use it: a node serves
`Handler` on its own port (`/rv` for signalling, the embedded web client for the rest, and an empty
ICE list), and `solodawn rendezvous` runs `Options.Serve`, which adds STUN, TURN over UDP and TLS,
and certificates. The protocol is in [rendezvous](../../planning/contracts/rendezvous.md) sections
1 to 3 and 6. A standalone service whose operator turned a sign-in provider on also has accounts,
whose contract is [account](../../planning/contracts/account.md); a node's handler never has.

## Files

| File | Holds |
| --- | --- |
| `server.go` | `Handler`, HTTP security headers, the `/rv` WebSocket: handshake, routing of `to`, `watch`, `ice` and `quota` frames, per-receiver queues, the frame that ends a connection after what is queued for it; the account requests on the same mux when accounts are on |
| `room.go` | pairing and hosted rooms: `join`, `leave` and `room` frames |
| `relay.go` | the TURN server, credentials, `ready` and `ice` answers (with `hosts`, `acct` and `pty`), the relay's own addresses and relay port holding |
| `limits.go` | allocations per device and per source, and permissions per client |
| `quota.go` | the daily relay ledger of each device |
| `standalone.go` | `Options`, `PortRange`, `Serve`, and whether the options turn accounts on |
| `account.go` | `AccountStore`, the seam to the database; the signed requests `acct.me` and `acct.bind` with their checks, the state they answer, and the error body |
| `oauth.go` | the provider configuration, `/auth/providers`, the start and the callback of a sign-in, the state of a sign-in, what Google and GitHub say of a person, and the fetch of the person's image |
| `session.go` | the two cookies and the stored hash of a session, signing in and out, and who is given relay credentials |
| `devlog.go` | the frames `acct` and `devlog`, the copy of a bound person's device log kept current from them, what follows an entry it gains (passing it on, a revoked device, a login request that ends), and when a device was last connected |
| `login.go` | login requests (`acct.login`, `acct.deny`, the frames `login` and `login.done`), the lookup of a person by a login, and the stored image |
| `tls.go` | certificates (supplied or ACME), the shared port that hands a TLS connection to HTTPS or TURN, idle stream limits |
| `truncated*.go` | reading one datagram where a long one is cut or fails (on Windows, `truncated.go` skips the failed reads) |

## Invariants

- **Handshake.** A device is known by its key: the server sends a challenge, the client answers with
  its signature, and a connection that does not within the wait is closed. The signature names the
  server, so an answer that another server got is refused: by `--domain` alone where the service has
  one, and otherwise by the address the connection reached, the name of the computer, or `localhost`
  where that address is a loopback one, never by the request's `Host` (`server.names`,
  [rendezvous](../../planning/contracts/rendezvous.md) 2.1). A second connection of a
  device replaces the first, which is closed with status 4000.
- **Frames.** At most 16 KiB each, and at most 120 in 10 seconds per connection; a connection over
  the limit or sending an unknown or malformed frame is closed.
- **Routing.** A frame for a device that is not connected is answered `offline`. A receiver's queue
  holds at most 16 frames of one sender and 32 from senders off its watch list; a frame over that is
  dropped and both connections stay open.
- **Rooms.** A room id is 32 hex digits, a room holds two devices and lives 15 minutes, and one
  connection is in at most 16 rooms. A third device is told the room is full.
- **Hosted rooms.** A `join` with `data` makes the connection the room's host and `data` its card;
  every server of this version says `hosts` in `ready` and in each `ice` answer. Each device that
  waited in the room, and each that joins later, gets `joined` and the card and is not kept; any
  device's `room` frames for that room go to the host. A hosted room has no 15 minutes: it ends at the host's `leave` or
  with its connection. A connection hosts at most 16 beside the 16 it is in; a room that has a host,
  and a 17th hosting, are answered `full` and the connection stays. The 16-room check of a `join`
  comes first, so a device already in 16 rooms that joins a hosted room is disconnected.
- **Relay.** A TURN username carries an alias of the device (an HMAC under the process's secret), not
  its id. A credential is checked when an allocation opens; the daily quota bounds what a relayed
  connection moves. Limits: 32 allocations per device, 128 per source (an IPv4 address or an IPv6
  /64), 64 peer permissions per client. Refused allocations are counted and logged at most once a
  minute.
- **Shared port.** On the signalling port a TLS connection goes to TURN when its ALPN is `stun.turn`
  and otherwise to HTTPS by its server name. A source has at most 256 connections open on it.
- **HTTP headers.** Every HTTP response sets `X-Frame-Options: DENY` and
  `Content-Security-Policy: frame-ancestors 'none'`, and adds
  `Strict-Transport-Security: max-age=31536000` on TLS connections.
- **Without a domain** the service is plain HTTP for signalling only, with no STUN or relay.
- **Terminal mark.** A service started with `--relay-terminal` says `pty` in `ready` and in every
  answer to `ice`; a node's handler never does.

## Accounts

What the service does is [account](../../planning/contracts/account.md) and
[rendezvous](../../planning/contracts/rendezvous.md) 2.4; this is how the package holds to them.

- **On or off.** `Options.accounts` reads the file of `--oauth` once, at start. A provider is on
  with a client id and a client secret; a file that is missing or turns none on leaves accounts
  off, and a file that does not read is an error. Off, nothing is registered: `/auth/…` and
  `/api/…` are answered 404 by the file server as before, `ready` says no `acct`, relay credentials
  go to every device, and the function that opens the database is never called, so no file is
  made. `--accounts` without `--oauth`, or the reverse, is refused before anything starts.
- **The database** is behind `AccountStore`, which `Serve` is given a function to open
  (`internal/node` passes `store.OpenAccounts`): `gates.toml` keeps this package from importing
  `internal/store`, and the store judges no entry.
  The service judges every device log with `internal/identity` and tells the store which devices
  are valid, as the complete set, never a difference.
- **Sign-in.** A `state` is a random id, remembered in memory for 10 minutes with its provider
  and, for a link, the account that started it, and used once. At most 4,096 are remembered:
  starting a sign-in needs no session, and the process that holds them also signals and relays,
  so while that many are held a start remembers nothing and is a `302` to the failure address,
  like a callback that fails. The browser's copy is a cookie
  named as the session cookie is: `__Host-solodawn-state` with `Secure` on a TLS connection,
  `solodawn-state` on plain HTTP, both `HttpOnly`, `SameSite=Lax`, `Path=/`. The callback asks
  the provider's token address for JSON, reads the user address once, and never stores or logs
  the token. One HTTP client asks the provider: 5 seconds for an answer, at most 64 KiB, no
  redirect followed. Every failure of a callback is a `302` to `/?auth=failed#/onboarding`.
- **What a failed callback logs.** One line, only when the `state` was accepted: the provider,
  the step (`token exchange`, `profile read` or `store write`) and the HTTP status of the
  provider's answer, 0 where there was none. A callback that fails before or at the `state`
  logs nothing, because anyone can make one; no line has the code, a token or an error text.
- **The image** is fetched only over HTTPS from `avatars.githubusercontent.com` or a host under
  `googleusercontent.com`, or from the scheme and host of a `user_url` the operator configured (a
  stand-in in tests is plain HTTP). It is kept when its bytes are a PNG or a JPEG.
- **Session.** 32 random bytes in the cookie, their SHA-256 in the store, 30 days. The cookie is
  `__Host-solodawn` with `Secure` on a TLS connection and `solodawn` without it on plain HTTP;
  the name is chosen by the connection, so the plain name is no session over TLS.
- **Signed requests** make the five checks of section 4 in its order: a live session (401), the
  body, the payload and its type (400 `bad_request`), the signature (400 `bad_sig`), `ts` within
  two minutes (400 `stale`), and the pin (401). The first request that passes the first four pins
  the session to its signer. The signature is check 1 of the envelope contract, made by
  `identity.OpenCommand`, of which only `bad_sig` is read: a payload for this service has no `to`,
  and the session stands for the known-device check.
- **Binding.** One lock, `accounts.writer`, serialises every write of a copy: a bind, from its
  checks against the stored binding to `Bind`, and a `devlog` frame, from the copy its entries
  are judged against to `Extend`; it is held until what follows is sent, and the server's lock
  is taken after it, never before. A person who is bound again only extends the copy: the copy
  must be the beginning of the log that is sent, else 409 and nothing changes; the entries it
  lacks are appended, and the stored claim becomes that request's.
- **The copy in memory.** `accounts.copies` keeps, for each bound person whose copy was needed,
  the log as it was read from the store and judged from entry 1; `Bind` and `Extend` keep it in
  step, so the store's copy is read and its signatures are verified once for a person, and a
  frame verifies only the entries it brings. It is guarded by `accounts.writer`, which `acct.me`
  and a lookup therefore take as well. A person without a copy is not kept, so the number of
  bound accounts bounds it. An `Extend` that fails drops the person's log, which was already
  ahead of the store, and a person whose account moved to another is dropped; a `Bind` that
  fails leaves it as it was.
- **Account frames.** `acct` and `devlog` are handled outside the server's lock; on a service
  without accounts, and `devlog` before `acct`, they are an unknown frame and close the
  connection. A connection of a person is one whose latest `acct` named that person and whose
  device is valid at the end of the copy of that person's log, judged when a frame is sent:
  only such a connection is sent the copy, the entries it gains, and a `login` frame. A device
  that is valid in a copy and names another person, or nobody, is sent none of them.
- **Entries.** A `devlog` frame may come from any connection that said `acct`. Its entries are
  judged against the copy with `identity.Log.Apply`; those it accepts go to `Extend` alone, with
  the complete set of valid devices. They are then sent, in frames of at most 16 KiB, to the
  connections of the person from before and after them, except the one they came from.
- **A revoked device** is one that was valid in the copy before the entries and is not after
  them. Its sessions in the person's account are deleted (`CloseSessionsOf` with that account),
  and its connection of that person is sent the entry and then closed: a closing frame is queued
  behind the entry, so the entry is written first. Its sessions in another account, and a
  connection that names another owner, are left: anyone can write a device id into a log of
  their own and revoke it there. A `revoke` of a device that was not valid in the copy removes
  nothing.
- **Last connected.** `Seen` is called when a device that is valid in some copy authenticates
  and when its connection ends, under the server's lock.
- **Login requests** are in memory, one per account, for 10 minutes; a new one replaces the one
  before, and one that is past its deadline is deleted when it is next looked at. The `login`
  frame carries the person the account is bound to. A request ends with `login.done` to the
  asking device, when that device said `acct`: `true` when an entry the copy gained made it
  valid, by a frame or by a bind, `false` when a valid device of the person refused. How it
  ended is kept in `accounts.ended`, by the asking device, until the request's deadline or that
  device's next request, and is sent again after each `acct` of a connection that is not one of
  the person: a frame that was sent is not known to have been read
  (`planning/contracts/account.md` section 6). Ends past their deadline are deleted when another
  request ends.
- **Lookup and image** need a live session and no signature. A lookup answers the person's valid
  browsers, the one last connected first, and the GitHub login as the store has it; nothing for
  a login that matches no identity whole, or whose account is bound to nobody.
- **Relay credentials.** With accounts, `ready` and each answer to `ice` carry TURN entries only
  for a connection whose WebSocket request carried the cookie of a live session, or whose device
  is valid in the copy of a bound person's log; it is asked of the store for each frame, while
  the server's lock is held. A store that fails gives none.

## Limitations

- With `--listen` alone the service's origin is `http://` and the request's `Host`, and the
  session cookie has no `Secure`: a service behind a proxy that ends TLS for it is not served by
  this.
