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
| `server.go` | `Handler`, HTTP security headers, the `/rv` WebSocket: handshake, routing of `to`, `watch`, `ice` and `quota` frames, per-receiver queues; the account requests on the same mux when accounts are on |
| `room.go` | pairing and hosted rooms: `join`, `leave` and `room` frames |
| `relay.go` | the TURN server, credentials, `ready` and `ice` answers (with `hosts`, `acct` and `pty`), the relay's own addresses and relay port holding |
| `limits.go` | allocations per device and per source, and permissions per client |
| `quota.go` | the daily relay ledger of each device |
| `standalone.go` | `Options`, `PortRange`, `Serve`, and whether the options turn accounts on |
| `account.go` | `AccountStore`, the seam to the database; the signed requests `acct.me` and `acct.bind` with their checks, the state they answer, and the error body |
| `oauth.go` | the provider configuration, `/auth/providers`, the start and the callback of a sign-in, the state of a sign-in, what Google and GitHub say of a person, and the fetch of the person's image |
| `session.go` | the session cookie and its stored hash, signing in and out, and who is given relay credentials |
| `tls.go` | certificates (supplied or ACME), the shared port that hands a TLS connection to HTTPS or TURN, idle stream limits |
| `truncated*.go` | reading one datagram where a long one is cut or fails (on Windows, `truncated.go` skips the failed reads) |

## Invariants

- **Handshake.** A device is known by its key: the server sends a challenge, the client answers with
  its signature, and a connection that does not within the wait is closed. A second connection of a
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

What the service does is [account](../../planning/contracts/account.md) sections 2 to 4 and 10;
this is how the package holds to it.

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
  and, for a link, the account that started it, and used once. The browser's copy is the cookie
  `solodawn-state` (`HttpOnly`, `SameSite=Lax`, `Path=/auth`). The callback asks the provider's
  token address for JSON, reads the user address once, and never stores or logs the token. One
  HTTP client asks the provider: 5 seconds for an answer, at most 64 KiB, no redirect followed.
  Every failure of a callback is a `302` to `/?auth=failed#/onboarding`, and nothing is logged
  for it: anyone can make a callback fail.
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
- **Binding.** One lock serialises every write of a copy, from the checks against the stored
  binding to `Bind`. A person who is bound again only extends the copy: the copy must be the
  beginning of the log that is sent, else 409 and nothing changes; the entries it lacks are
  appended, and the stored claim becomes that request's.
- **Relay credentials.** With accounts, `ready` and each answer to `ice` carry TURN entries only
  for a connection whose WebSocket request carried the cookie of a live session, or whose device
  is valid in the copy of a bound person's log; it is asked of the store for each frame, while
  the server's lock is held. A store that fails gives none.

## Limitations

- The account frames of [rendezvous](../../planning/contracts/rendezvous.md) 2.4 (`acct`,
  `devlog`, `login`, `login.done`), login requests (`/api/login`, `/api/login/deny`), the lookup
  and the image path (`/api/lookup`, `/api/avatar/…`), the time a device was last connected, and
  what follows a `revoke` (its sessions deleted, its connection closed) are not built yet. Until
  they are, a service with accounts says `acct` and closes a connection that sends `acct`, as it
  closes one for any unknown frame.
- With `--listen` alone the service's origin is `http://` and the request's `Host`, and the
  session cookie has no `Secure`: a service behind a proxy that ends TLS for it is not served by
  this.
