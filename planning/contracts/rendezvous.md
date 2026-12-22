# Contract: rendezvous (signalling, STUN, relay)

The rendezvous service lets two devices exchange the few messages needed to
open a WebRTC connection, tells them their public address, and relays
ciphertext when no direct path exists. Without accounts it stores nothing;
a hosted room's `data` is in memory while its host is connected. A service
whose operator turned accounts on also keeps what `contracts/account.md`
section 9 lists, in one database file, and nothing else.

The same signalling handler runs in every node, so a peer that can reach a
node's address needs no server at all.

## 1. Endpoints

| Endpoint | Where | Purpose |
| --- | --- | --- |
| `wss://<host>/rv` | rendezvous | signalling |
| `ws://<node address>:47800/rv` | every node | signalling, same protocol, no ICE servers offered |
| `stun:<host>:3478` (UDP) | rendezvous | public address discovery |
| `turn:<host>:3478` (UDP), `turns:<turn host>:443` (TLS) | rendezvous | relay |
| `https://<host>/` | rendezvous | static web client and `install.md` |
| `https://<host>/auth/…`, `https://<host>/api/…` | a rendezvous with accounts | sign-in and the account requests (`contracts/account.md` sections 3, 4 and 8); 404 on one without, and on every node |
| `http://localhost:47800/` | every node | static web client for the local browser |

A node asks for 47800 (TCP signalling and the local web client, UDP ICE) and
47801 (ICE-TCP), and takes a free port in place of one that is taken (both ICE ports
together; the web port separately). 47802
(beacon) is not used: the beacon was cut on 2026-11-21. HTTPS and TURN over
TLS share port 443, chosen by the TLS server name `[verified, S-6]`, local CA
only (`risks.md` T-11).

**Local delivery.** On its own handler a node counts as connected under its
device id, without a WebSocket: a `to` for it reaches it as `from`, its
`presence` is always `on`, and it sends `to` and joins or hosts rooms there
like a client. A pairing node joins the room there and on each rendezvous it
uses, and a home hosts its open invitation codes there too
(`contracts/step-2/people.md` 2.6), so `solodawn open` pairs and a browser on
`localhost` joins by code. Nothing is forwarded to other nodes.

## 2. Signalling protocol

WebSocket, text frames, one JSON object per frame, at most 16 KiB per frame
(evidence 14). Every field shown for a frame is always present
(`contracts/conventions.md` section 2), except as 2.1 says. A client sends at
most 90 frames in any 11 seconds per connection, queueing the rest, and no `to`
over 16,382 bytes. The server closes a connection that sends a larger frame,
more than 120 frames in 10 seconds, a frame it cannot read, an unknown `t`, a
`k` in `to` or `watch` that is no device id (`contracts/envelope.md` section 2),
a `watch` of more than 64 keys, a `join` without `data` of a 17th room, or a `to` whose `from`
would exceed 16 KiB (the target gets none). A receiver queues at most 128
frames, 16 per sender and 32 from senders off its watch list; more are dropped
for it, closing nothing; the sender's offer timeout and back-off cover it.

### 2.1 Handshake

```
server -> {"t":"challenge","nonce":"q0J…","named":true}
client -> {"t":"auth","k":"<device id>","s":"<signature>"}
server -> {"t":"ready","ice":[ … ],"ttl":3600,"hosts":true}
```

- `s` = Ed25519 signature over `"solodawn/rv/2\n"`, the server's host, `"\n"`
  and the nonce's base64url text as in the `challenge` frame, held to check 1
  of `contracts/envelope.md` section 3 with this prefix. A connection not
  authenticated within 10 seconds of its `challenge` is closed; a new
  connection for a device id replaces the previous one, which the server
  closes with status 4000.
- The **host** is that of the URL the device dialled, so a server cannot use
  the answer at another server: in lower case and ASCII (IDNA), without the
  port, the brackets of an IPv6 address or a final dot; an IPv6 address in its
  short form (RFC 5952) without a zone, and an IPv4 address written as an IPv6
  one as the IPv4 address. The vectors hold examples
  (`contracts/vectors.md`).
- A service with `--domain` accepts that domain alone. A server without one,
  as every node is, accepts the address at which the connection reached it;
  the name of its computer, the first label of that name, and that label under
  `.local`; and `localhost` on a connection that reached it at a loopback
  address. No server reads the host from the `Host` header, which the one who
  connects chooses. So a server that devices reach by another DNS name, or
  through a translated address, needs `--domain`.
- `named` is optional: `true` from a server that reads this answer. Up to
  v3.0.0-rc.16 the signature covered `"solodawn/rv/1\n"` and the nonce, and
  named no server. Until v3.0.0 a server accepts both forms, and a node gives
  the old one only to the official rendezvous (section 4) when its `challenge`
  has no `named`; a browser always gives the new one. v3.0.0 ends the old form
  ([decision](../../docs/decisions/implemented/bug-fix/2026-12-16-rendezvous-answer-names-the-server.md)).
- `ice` is a list in the shape of `RTCIceServer`; a node's own handler answers
  `ready` with `"ice":[]`. `username` and `credential` are present on TURN
  entries (`turn:` and `turns:` URLs) and absent on STUN entries:

```json
[{"urls":["stun:rv.example:3478"]},
 {"urls":["turn:rv.example:3478?transport=udp",
          "turns:turn.rv.example:443?transport=tcp"],
  "username":"1763603600:<alias>","credential":"<mac>"}]
```

- Relay credentials expire after `ttl` seconds. `{"t":"ice"}` gets fresh ones:
  `{"t":"ice","ice":[…],"ttl":3600,"hosts":true}`. A client asks before a
  connection attempt when its credentials are older than half their `ttl`.
- `hosts` is optional: `true`, in `ready` and in every answer to `ice`, from a
  server that has hosted rooms (2.2). A device sends a `join` with `data`, or
  a `leave`, only on a connection whose server says it.
- `acct` is optional: `true`, in `ready` and in every answer to `ice`, from a
  server that has accounts. A device sends the frames of 2.4 only on a
  connection whose server says it. With `acct`, the `ice` list has TURN
  entries only for some connections (section 3).
- `pty` is optional: `true`, in `ready` and in every answer to `ice`, from a
  server started with `--relay-terminal`: its operator lets terminal bytes
  pass its relay (section 3).
- A node's own handler says `hosts`, and neither `acct` nor `pty`.

### 2.2 Messages after `ready`

| Client sends | Server does |
| --- | --- |
| `{"t":"to","k":"<target>","env":{…}}` | if the target is connected, sends it `{"t":"from","k":"<sender>","env":{…}}`; otherwise answers `{"t":"offline","k":"<target>"}` |
| `{"t":"watch","k":["<id>",…]}` (at most 64) | replaces the watch list; sends `{"t":"presence","k":"<id>","on":true}` or `false` now and on every change |
| `{"t":"join","room":"<room id>"}` | puts the client in a pairing room of at most two; when the second arrives sends both `{"t":"joined","room":"<room id>"}`; a third gets `{"t":"full","room":"<room id>"}` and is not joined |
| `{"t":"join","room":"<room id>","data":{…}}` | **hosts** the room and keeps `data`: each device waiting in it gets `joined` and `{"t":"room","room":"<room id>","data":{…}}` and is out of it. From then on every other client that joins gets those two frames and is not kept; a `room` frame for this room from any other connection goes to the host. A room that has a host, and the 17th room a connection would host: `full`. The host gets no `joined` |
| `{"t":"leave","room":"<room id>"}` | ends the room when this connection hosts it; otherwise nothing |
| `{"t":"room","room":"<room id>","data":{…}}` | forwards the same object to the other member of the room; in a hosted room, to its host |
| `{"t":"quota"}` | answers `{"t":"quota","used":3250000,"limit":52428800}` for this device, today |

The server never reads `env` or `data`. A room id is the 32 lower-case hex
characters of `contracts/envelope.md` section 6. Rooms disappear when empty or
after 15 minutes; a connection is in at most 16. A hosted room has no 15
minutes: it lasts until `leave` or the end of its host's connection, and a
connection hosts at most 16, beside those it is in. A device sends its `pair`
message only after `joined`, and again after each later `joined`. A host
sends it as the `data` of its `join`.

### 2.3 Signalling payloads (inside `env`)

`env` is a signed envelope (`contracts/envelope.md`). Payload types:

| `t` | Extra fields | Meaning |
| --- | --- | --- |
| `offer` | `to`, `conn`, `sdp`, `probe` | start connection `conn`; `probe` true (no relay candidates, an attempt to replace a relayed connection) is refused: the probe is not built (section 5) |
| `answer` | `to`, `conn`, `sdp` | accept |
| `ice` | `to`, `conn`, `cand`, `mid` | one trickled candidate |
| `invited` | `to`, `g`, `id`, `name`, `by`, `expires` | a home tells a device of an invited person that an invitation by person is open (`contracts/step-2/people.md` 2.7). It has no `conn` and starts no connection; none of the rules below is about it |

`conn` is a random id (`contracts/conventions.md` section 2). A receiver drops
a `from` whose `k` is not the `k` of its envelope. Rules:

- **Who offers.** The client side: a browser to a node (pairing included), a
  host to a home; never a home, so there is no glare. Two nodes that are each a
  client of the other each offer under their own `conn`; neither replaces the
  other (section 5.1, points 3 and 5).
- **Fan-out.** The offerer sends its offer and candidates on every signalling
  path it has for the target (section 4). The answerer answers each copy on the
  path that delivered it, and sends each candidate on every path it has for the
  offerer when gathered. Copies are told apart by sender and `conn`.
- **Trickle.** Descriptions go out as soon as set and candidates trickle as
  `ice` payloads; nobody waits for gathering (evidence 12), and no
  end-of-candidates is sent or awaited. A receiver holds candidates that come
  before their description, by sender and `conn`, at most 64 per attempt for at
  most 30 seconds, applies each distinct one once and drops retired ones.
- **Acceptance.** The receiver applies an offer only if the envelope passes
  `contracts/envelope.md` section 3; anything else gets no answer.
- **Once only.** A receiver remembers each processed (signer, `conn`) until its
  clock is strictly past the offer's `ts + 120000` ms (`contracts/envelope.md`
  section 3, check 5), across a close or a restart. A remembered offer starts
  and closes nothing: a copy for a live connection gets the
  same answer on its own path once there is one; a retired one is ignored.
- **One inbound connection per device** (section 5.1, point 4). First applying
  a valid ordinary offer, the node closes that signer's previous inbound
  connection before the new checks, serialised per signer, but not the
  connection it offered to that device. A probe offer is refused (the probe
  was cut on 2026-11-21, section 5.1, point 10).
- The offer creates one data channel labelled `ctl`, ordered and reliable.

### 2.4 Account frames

Only a server that says `acct` (2.1) has them, and only on a connection
whose client sent `acct`: an older client is sent none, and to an older
server, or before `acct`, each of them is an unknown `t`. What the server
and the devices do with them is `contracts/account.md` sections 5 and 6.

| Frame | Direction | Meaning |
| --- | --- | --- |
| `{"t":"acct","user":"<user id>"}` | client to server | this client reads the frames below. `user` is optional: the person the client's device belongs to, left out by a device that belongs to nobody. Sent after each `ready` that says `acct`, and again when the device's owner changes; the latest one counts |
| `{"t":"devlog","user":"<user id>","entries":[{"p":"…","k":"…","s":"…"}]}` | both | entries of one person's device log, in order: the frame of `contracts/datachannel.md` 3.1. To the server: a device's own owner's log. From the server: the copy it keeps of the log of the `user` this connection named, whole after `acct` and each new entry after that. A log that does not fit in one frame goes in several |
| `{"t":"login","id":"<id>","user":"<user id>","k":"<device id>","device":"…","browser":"…","zone":"…","at":<time>}` | server to client | the device `k` signed in to the account bound to `user` and asks to be added. The receiver acts on it only when `user` is its own owner |
| `{"t":"login.done","id":"<id>","ok":true}` | server to client | to the device that asked: `ok` is `true` when the copy of the log holds it as a valid device, `false` when a device of the person refused. Sent again after each `acct` of that device until the deadline of its request (`contracts/account.md` section 6) |

- `user` is always in `devlog` and `login`. The server sends a person's
  `devlog` and `login` only on a connection that named that person in
  `acct` and whose device is valid in the copy of that person's log
  (`contracts/account.md` section 5).
- These frames count toward the limits of this section like any other.

## 3. Relay

- Standard TURN with time-limited credentials: `username` = expiry (Unix
  seconds) + `:` + alias, the first 16 bytes of HMAC-SHA256(secret, device id)
  in base64url; `credential` = base64 HMAC-SHA1(secret, username). The secret
  is random per process start; the library's issuer and verifier take the alias
  `[verified, S-6]`. Expiry is checked when a credential opens an allocation;
  later requests on it pass while the HMAC matches.
- **With accounts** (2.1, `acct`), `ready` and the answers to `ice` carry
  TURN entries only on a connection whose WebSocket request carried the
  cookie of a live session, or whose device is valid in the copy of a bound
  person's log (`contracts/account.md` sections 3 and 5); every other
  connection gets the STUN entry alone. That is what makes signing in
  required on such a service: signalling, rooms and STUN stay open to every
  device, so a first computer can still be paired. The condition is judged
  when the frame is built. A node whose owner binds an account after the
  node got `ready` has no credentials until it asks for `ice` again, which
  it does before a connection attempt once its list is older than half its
  `ttl` (2.1).
- **Terminal bytes.** A node accepts `takeover.start`
  (`contracts/commands.md` section 2), and so opens a `pty:*` channel, on
  a relayed connection only when every rendezvous it uses said `pty` in
  its latest `ready` or answer to `ice`; otherwise it answers `relay`, as
  it does without the mark. A node cannot tell whose relay carries a
  connection, so one service that does not say it keeps the terminal to
  direct paths, which is the rule without the mark (R-132). The official
  service does not say it: its relay traffic is limited. The browser reads
  the same mark to offer the terminal on a relayed path. Watching a
  terminal (`watch:*`) stays on direct paths whatever the mark says.
  Record:
  [`2026-12-03-terminal-over-relay-switch.md`](../../docs/decisions/implemented/feature/2026-12-03-terminal-over-relay-switch.md).
- **Limits**: 32 allocations per device and 128 per IPv4 address or IPv6 /64,
  486 beyond; permissions for 64 peer IPs per client address, refreshes always
  allowed. Relay sockets take UDP ports 20000-29999 (`--relay-ports`), outside
  the ephemeral ports, which caps them all; the firewall must admit that range.
- **Quota**: bytes relayed for a device, both directions, all its allocations,
  per UTC day; default 50 MB, set by a flag. A packet counts its payload and 40
  bytes; once the quota is spent nothing passes, open allocations and empty
  packets included. Counters live in memory: a limit, not a budget. A node and
  `--no-relay` answer `{"t":"quota","used":0,"limit":0}`.
- Refused peers: non-global, private, carrier-grade NAT, 0.0.0.0/8,
  192.0.0.0/24, 198.18.0.0/15, 240.0.0.0/4, 64:ff9b::/96, 64:ff9b:1::/48,
  ::/96, ::ffff:0:0:0/96, 2002::/16, 2001::/32, fec0::/10, documentation
  ranges; loopback only for a loopback relay (tests). Operators' NAT64 prefixes
  (RFC 6052) cannot be listed: use the host firewall. Packets to the server's
  own addresses go only to its relay allocations. The relay sees DTLS
  ciphertext; a connection leaves it when ICE finds a direct pair or at its next
  reconnect (`flows/connect.md` B).

## 4. Finding a peer without the server

A node signals to a known device through its saved rendezvous URLs (and its own
handler, for a device on the same machine). The official rendezvous is
`wss://app.solodawn.ai/rv`, with its web client at `https://app.solodawn.ai/`,
run by the SoloDawn project. A node paired without `--rendezvous` that has no
saved URL saves the official one (`contracts/local.md` section 1).
`--rendezvous <url>` saves that URL instead: a self-hoster pairs with their
own, and `--rendezvous ws://localhost:<port>/rv` keeps a node on its own
handler only. The official service learns what any rendezvous learns: each
connected device's id and network address, the device ids it watches and their
presence, room ids, the messages of pairing and invitation rooms (not
encrypted, and kept in memory for a hosted room while its host is connected),
and the signalling payloads, which are signed but not encrypted (SDP and ICE
candidates, including local addresses). A relayed connection passes DTLS
ciphertext. It writes none of it to disk. With accounts it also learns, and
stores, what `contracts/account.md` section 9 lists.

Not built: the local-network beacon (UDP multicast, port 47802) was cut on
2026-11-21 (`internal/peer/README.md`, "Limitations"). The `Beacon` payload
type stays in `internal/proto`; no code sends or reads it.

Remembered addresses: a node remembers none for its own signalling (PR-2
cancelled on 2026-11-22). It stores a home's `addrs` in `peer`
(`internal/host/join.go`) and passes them on when a home moves, but dials
none of them. A browser stores the `addrs` of each node's `welcome`
(`web/src/lib/owner.ts`) and signals on them as well as on its rendezvous
URL (`web/src/lib/net.svelte.ts`); from an HTTPS page a `ws://` one is
blocked (`risks.md` T-18).

A page served over HTTPS may not open `ws://` to another machine, and whether
it may open `ws://localhost` is `[unverified]` (`risks.md` T-18). A browser
with no reachable rendezvous reaches only the node on its own machine,
through that node's handler: step 1 forwards no signalling to other nodes
(`risks.md` K-2).

## 5. ICE configuration

Node (pion). `[verified, S-1]` marks what spike S-1 showed with pion 4.2
and with Chromium, Firefox and WPE WebKit on Linux, `[verified, A.1]` what
the review of section 5.1 measured. "Evidence n" is entry n of
`contracts/rendezvous-evidence.md`, which also lists what is unverified.

- **UDP.** As section 5.1, point 3, says. The configured port (default
  47800) is given to pion with `SetICEUDPMux`, one mux for each local
  address `[verified, S-1 and A.1]`.
- **TCP.** An ICE-TCP passive listener on 47801 (`SetICETCPMux`), for the
  connections a node answers and for those it offers `[verified, S-1]`.
- Host candidates on IPv4 and IPv6, including IPv4 loopback (127.0.0.1) for a
  browser on the same machine, server-reflexive by STUN, relay by TURN.
- The node asks no router for a port mapping (UPnP and NAT-PMP were cut on
  2026-11-21). A port is reachable from outside only if its owner forwards it
  (section 5.1, point 8).
- Queries the `.local` names that browsers give instead of their host
  addresses (`SetICEMulticastDNSMode`, query only). A name that does not
  resolve is no obstacle: in S-1 the connections used the browser's
  address as its checks showed it (peer-reflexive) `[verified, S-1]`.
- No `probe` connection without TURN is built (cut on 2026-11-21): not every
  browser leaves the relay by itself `[verified, S-1]` (evidence 13), and a
  relayed connection moves to a direct pair only when ICE finds one or at the
  next reconnect.

### 5.1 Ports: why a node offers from sockets of its own

1. **What was seen** `[verified, S-1]`. With both nodes on UDP 47800 for
   all connections, opening the reverse connection silenced the first. With
   the offerers on private UDP sockets both answered (evidence 1).
2. **Why: the last registration wins.** Each underlying pion UDP mux maps
   an observed remote IP and port to one ICE connection. For an unknown
   endpoint, the USERNAME of a STUN request can identify the local ICE
   username fragment. For a known endpoint the existing map wins, also for
   incoming STUN. A write to that endpoint can transfer the registration.
   DTLS and SCTP traffic then follows the registered owner (evidence 2).
3. **Rule.** On each eligible local IPv4 or IPv6 address, a node reserves
   its configured UDP port for the host candidates of the connections it
   answers. Each connection it offers gathers its UDP candidates on
   sockets of its own, with ports the system assigns. Both roles may use
   the passive TCP listener. STUN and TURN candidates describe the sockets
   or allocations that produced them. A browser controls its own socket
   allocation. Concurrent offers: `[verified, A.1]` (evidence 3).
4. **Reconnecting: close first.** A restart or an expired NAT mapping can
   make a new offerer appear at an endpoint still registered to an old
   connection. How long recovery takes depends on which candidates can be
   checked; no figure is promised (evidence 4). Hence "One inbound
   connection per device" in section 2.3. Three cases lie outside it:
   - An answering node that restarts clears its own mux.
   - A NAT can recycle an endpoint to a different device. Same-signer
     teardown cannot clear that old registration, and closing connections
     by public IP would disconnect unrelated peers.
   - Two browser tabs that share one device key share the ordinary
     inbound slot under this policy; one connects (`flows/connect.md` F).
5. **Not chosen: one connection per pair of nodes, used both ways.** Each
   direction has its own `conn` and one offering client that owns `hello`,
   commands, reconnect and probing; a node can answer as a home while it
   offers as a host. Simultaneous offers address different peer
   connections, so neither meets SDP glare. Sharing one `ctl` would need
   agreement on which connection survives and how both sessions resume.
6. **Not chosen: a second fixed port for offering.** One configured UDP
   port is kept. A second, shared offering port only separates the opposite
   directions. Port mapping was cut on 2026-11-21 and S-8 on 2026-11-22, so
   this is not reconsidered.
7. **Hole punching** remains available; its success rate is not measured.
   ICE checks compatible host, reflexive and relay candidates. A live NAT
   mapping and a live local socket are two things, and either can outlive
   the other (point 4). Two peers behind one NAT can use reachable
   LAN host candidates; using each other's public mappings from inside it
   requires hairpinning, and if LAN routing or client isolation also blocks
   the host path, another working pair is needed. Hole punching across
   different NATs on ephemeral offer sockets is evidence 7; S-8, which was to
   measure it, was cancelled on 2026-11-22.
8. **Port forwarding.** A forward the owner sets up to 47800/UDP benefits
   answered connections (`risks.md` K-19); the node asks the router for no
   mapping (cut on 2026-11-21). If the other direct UDP and IPv6 paths
   fail, a pion answerer can dial the passive TCP endpoint the offerer
   advertises: verified on Linux with only the offerer's listener reachable
   `[verified, A.1]` (evidence 8). TURN is used when no direct pair works.
9. **Remembered addresses** were cut with PR-2 (section 4). ICE candidates
   are gathered anew for each connection.
10. **The relay-free probe** was cut on 2026-11-21. What was measured for
    it stays in `contracts/rendezvous-evidence.md` (entries 10 and 13).

Browser: `RTCPeerConnection` with the `ice` list from `ready`.

What ICE gives without more code: it checks compatible pairs as they become
available and nominates a working pair; a higher-priority path found later
takes effect only if ICE moves to it or at the next reconnect. Which direct paths step 1 tries together,
with the relay on port 443 last, is R-131. TCP simultaneous open is not
among them: pion does not perform it `[unverified]`, and spike S-9 measures
what it would gain (`risks.md` Q-1).

## 6. Self-hosting

The operator's guide, with the deployment security measures, is
[`docs/cookbook/self-hosting.md`](../../docs/cookbook/self-hosting.md).

```
solodawn rendezvous --domain rv.example --turn-domain turn.rv.example
```

- Certificates for both names come from Let's Encrypt, or from the ACME server
  of `--acme-directory <url>` (a private step-ca, say), whose HTTPS is checked
  against the roots of `--acme-ca <pem file>` in place of the system's and for
  nothing else; or `--cert` and `--key` give one certificate for both names.
- `--relay-quota-mb 50`; `--no-relay`: TLS signalling and STUN only.
  `--listen <address>`: where signalling and the static files are served;
  alone, over plain HTTP without STUN or TURN, with the HTTP limits below.
- Shared TLS port: at most 256 open connections per IPv4 address or IPv6 /64;
  the handshake within 10 s; ALPN `stun.turn` (RFC 7443) to TURN, anything else
  by server name; HTTPS headers within 10 s, a keep-alive connection closed
  after 120 idle seconds, never an upgraded WebSocket; a TURN stream closed
  after 10 silent minutes, a write to it after 30 s unread. An accept error
  pauses accepting, 5 ms doubling to 1 s.
- `--accounts <file>` with `--oauth <file>`: accounts
  (`contracts/account.md` section 2). `--relay-terminal`: the service says
  `pty` (section 3); an operator who sets it will want a larger
  `--relay-quota-mb`.
- Without `--accounts`: no database, configuration file or accounts. Nodes
  and web clients reach the service by a rendezvous URL; the web client it
  serves defaults to its own origin.
