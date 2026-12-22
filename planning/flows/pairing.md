# Flow: pairing and the device list

Primitives are in `contracts/envelope.md` (pairing secret, `pair` message,
device log) and `contracts/rendezvous.md` (rooms). Rules: R-138, R-152.

Pairing always happens between one browser and one node. The browser offers
the connection. Section E adds a browser without a pairing, through an
account, where the rendezvous has accounts (`contracts/account.md`);
sections A to D hold with and without them.

## A. First run: a browser meets its first node

Actors: owner, browser (web client), the owner's AI on the computer, node,
rendezvous.

1. The browser has no key. It generates a device key and stores it.
2. The browser creates a pairing secret, authenticates to the rendezvous
   service, and joins the room derived from the secret.
3. The onboarding page shows a prompt that contains the address of
   `install.md` and the pairing secret, with a 10-minute countdown. When the
   page's origin is not one of the computer's own (below), the prompt also
   gives `--rendezvous <url>` with the page's own signalling URL,
   `wss://<host>/rv`, the official rendezvous's included, and names the
   release to download: the tag of the release whose build serves the page,
   or `dev` for a build that is not a release.
   At a `localhost`, `127.0.0.1` or `[::1]` origin the node of this computer
   serves the page (`contracts/rendezvous.md` section 1): the prompt says
   that the node is installed and running, gives `solodawn pair <secret>`
   without `--rendezvous` and without the download and SHA-256 steps, and
   adds that if the command says this computer already has an owner the AI
   should run `solodawn pair-browser` instead and give the person the link it
   prints to open in this browser (section C).
4. The owner copies the prompt to the AI on the computer to be added.
5. The AI follows `install.md`: download the release that the prompt names
   for this system, check its SHA-256, run `solodawn pair <secret> --name <label>`, with
   `--rendezvous <url>` when the prompt gives one. With the prompt of the
   node's own page (step 3) it only runs the command.
6. `solodawn pair` starts the node process if it is not running and hands it
   the secret over the local socket. On a Mac, from the app, it starts the
   node as the login agent (`contracts/local.md` section 11). The node
   generates its device key on first start. A node that already belongs to a
   person refuses: the command says so and points to `solodawn pair-browser`
   (section C).
7. With `--rendezvous <url>` the node saves that URL as its rendezvous,
   connects to it and waits for that connection. Without it, a node that has
   no saved rendezvous saves the official one (`contracts/rendezvous.md`
   section 4) and connects to it in the background without waiting
   (`contracts/local.md` section 1). The node then joins the room on the
   signalling paths it has: its own handler, which the page of its own
   computer signals on, and each rendezvous it is connected to. The service
   sends `joined` to both sides.
8. Both sides send their `pair` message and verify the other's `mac`. The
   page shows the node's label and fingerprint, which its `pair` message
   carries; the node's version arrives with `welcome` and its system with
   `host.info` (steps 10 and 11).
9. The browser sends a signed `offer` to the node; the node answers; ICE
   runs (`flows/connect.md`); the `ctl` channel opens.
10. Until the node has adopted the person, the connection carries only
    `hello` and `devlog`. The browser writes log entry 1 (genesis, itself)
    and entry 2 (`add` the node) and sends both in a `devlog` frame. The
    node, which belongs to nobody yet, adopts that person because the log
    is valid and the entry that adds the node is signed by the browser at
    the other end of this pairing connection (`contracts/envelope.md`
    section 6). The browser sends `hello` again and the new `welcome` says
    `owner: true`.
11. The node registers itself to start at login (on a Mac it already is,
    from step 6), then reports the AI CLIs it found on the machine in
    `host.info` (`contracts/datachannel.md` section 7).
12. For each CLI that allows more than one account type the owner picks one
    (R-50); the browser sends `agent.set`. The page moves on to "create your first group".
13. `solodawn pair` prints the result (label, fingerprint, path in use) and
    exits 0. The AI reports it to the owner.

Failure at any step shows the step and the reason on the page and in the
command's output. A browser and node that found each other but could not
connect say so, and point at a firewall on the computer or its network. The secret is discarded when pairing succeeds, fails, or
times out.

## B. Adding another computer

Same as A from step 2, started from "add a computer" in the web client. At
step 10 the browser appends one `add` entry for the new node and sends the
whole log in a `devlog` frame. The browser then sends the new entry, the
same way, to the owner's other nodes and to the homes it is connected to.

Add one device at a time. Two devices of the same person that each add a
device at the same moment write two different entries for the same version
(`contracts/envelope.md` section 4).

## C. Adding another browser

Used for a phone, a second browser, or after site data was cleared.

1. On any of the owner's nodes: `solodawn pair-browser` creates a secret,
   joins the room, and prints a link
   `https://<web client>/#pair=<secret>` (no QR code) followed by
   `fingerprint <fingerprint>` on the next line so the person can check
   the computer's fingerprint at step 4. The web client is
   the host of the node's first rendezvous, so a node that saved the
   official rendezvous at pairing (step A.7) gives a link to the official
   web client, `https://app.solodawn.ai/#pair=<secret>`. From the
   web client the owner can ask a node to do the same and display the link
   alongside that computer's fingerprint.
   That dialog marks the link used and shows the joining browser's
   fingerprint when the `add` entry that the node signed arrives (step 5).
2. The new browser opens the link, generates its key, joins the room. If it hears no `pair` message from the node within 10 seconds of reaching the rendezvous, pairing ends as used or expired.
3. `pair` messages are exchanged and verified. The browser offers; `ctl`
   opens.
4. The node appends an `add` entry for the browser, signed by the node, and
   sends the whole log to the browser in a `devlog` frame. An unowned browser
   opening a `#pair=` link shows the node's name and fingerprint and waits
   for the person to click "Trust this computer" before adopting and saving
   the device log; a node claiming `welcome.owner: true` cannot bypass this
   confirmation on an unowned browser, and is accepted on an already-owned
   browser only when the dialled node is already valid in that browser's
   stored owner log. Once the person confirms, the browser saves the log,
   sends `hello` again, reads `owner: true`, and now knows the owner's other
   nodes.
5. The node sends the new entry, the same way, to the homes and the owner's
   browsers it is connected to. Those browsers pass it on to the owner's
   other nodes (`contracts/envelope.md` section 4); until one has, those
   nodes refuse the new browser (`risks.md` K-24).

`solodawn open` on a node does the same for the local browser in one step: it
creates a secret, opens `http://localhost:47800/#pair=<secret>`, and prints
the link followed by `fingerprint <fingerprint>` on the next line. The page
uses the node's own handler, where the node joins the room
(`contracts/rendezvous.md` section 1, "Local delivery").

A second browser on the same computer, or one that has lost its key
(`risks.md` K-20 says how a key is lost and what the client does against
it), has no identity yet: it shows the onboarding page and is paired as a
new device, and for a lost key the owner revokes the old entry (section D).
Its onboarding prompt, given to the AI on a computer that is already set up,
ends at step A.6, where `solodawn pair` refuses because the node already has
an owner and points to `solodawn pair-browser`; on a local origin (step A.3)
the prompt tells the AI to run `solodawn pair-browser` instead and give the
person the link it prints to open in this browser.

## D. Revoking a device

Two screens send a `revoke`: "My devices", where the owner removes any
device but the last valid one, and "Sign out and remove this device",
where a browser removes itself (`contracts/account.md` section 7).

1. From any of the owner's browsers, the owner chooses a device and
   confirms. The dialog says that the device can never reach the owner's
   computers again with its key, and that this is not undone: it comes
   back only as a new device, paired or confirmed again.
2. That browser appends a `revoke` entry and sends it in a `devlog` frame to
   every node of the owner and every home it is connected to, and, where
   the rendezvous has accounts, to that service
   (`contracts/rendezvous.md` 2.4).
3. Each receiver that accepts the entry refuses new connections from the
   revoked device (`unknown_device`) and closes the connection it has with
   it. The account service passes the entry to the owner's connected
   devices, the revoked one included, deletes that device's sessions and
   closes its connection.
4. Receivers that were offline get the entry when they next connect to a
   peer that has it, or to the account service.
5. A browser that reads a `revoke` of itself in its owner's log deletes
   its key, its owner and its log, and starts again as a new device.

The last valid device of a person is never revoked: every implementation
of the log refuses that entry (`contracts/envelope.md` section 4, rule 6),
and the screens do not offer it.

## E. Adding a browser by signing in

Where the rendezvous has accounts. Actors: owner; N, the new browser; D, a
browser of the owner that is signed in; AS, the account part of the
rendezvous; the owner's nodes. Contract: `contracts/account.md` section 6.

1. N has no key. It generates a device key and stores it; it belongs to
   nobody.
2. The owner signs in on N with Google or GitHub. AS sets a session.
3. N sends `acct.me`, signed with its key. The account is bound to the
   owner and N is not in the copy of the owner's log: `pending`, with that
   copy and which of its devices are connected.
4. N sends `acct.login` with what it says of itself. AS answers the id of
   a login request and its deadline, 10 minutes ahead, and sends `login`
   to the owner's connected devices.
5. N shows the waiting page: its two-digit number, its own fingerprint,
   the owner's computers greyed out, and the time left. It shows no group:
   AS knows none.
6. D gets `login` with its own owner as `user` and shows the card: N's
   fingerprint, what N said of itself, and three numbers.
7. The owner compares and picks N's number on D. D appends an `add` for N
   to the owner's log and sends it to the nodes and homes it is connected
   to and, in a `devlog` frame, to AS.
8. AS appends the entry to its copy, sends it to the owner's other
   connected devices, nodes included, and sends N `login.done` with
   `ok: true`. A page of N that connects later, for example after a reload,
   is sent it again (`contracts/account.md` section 6).
9. N sends `acct.me` again, gets `in` with the log, and adopts the owner
   (`contracts/envelope.md` section 6, by account).
10. N connects to the owner's nodes as any of the owner's browsers does;
    they hold the `add` from step 7 or 8. N reads its groups from them.

- **Another number, or "not me"** at step 7: D sends `acct.deny`; AS sends
  N `login.done` with `ok: false`, and N says that the sign-in was not
  confirmed. D advises the owner to change the password of the Google or
  GitHub account when the sign-in was not theirs.
- **Nobody answers**: at the deadline N says so. N may ask again, which
  makes a new request with a new number.
- **No device at hand.** N's page says how to go on without one: on one of
  the owner's computers, `solodawn pair-browser` prints a link for N
  (section C), or `solodawn open` uses that computer's own browser. The
  node's `add` for N reaches AS from N and from the node, and N's next
  `acct.me` answers `in`: the signed entry is the proof, and nothing N
  says of itself is. The person compares the fingerprint the command
  printed with the one N shows, as in section C: a link from someone
  else's computer would make N a device of that person, and `acct.me`
  would then answer `conflict`, never a silent change of the binding.
- **Every device is lost.** N offers to start again: it writes entry 1 of
  a new log for itself and binds the account to it with `replace`
  (`contracts/account.md` 4.2). The groups of the lost computers are not
  recovered by this (R-134).
- **A browser that already belongs to the owner** (added by a pairing
  link, before or after the account was bound) signs in and gets `in` at
  step 3: there is nothing to confirm. Before leaving for the provider
  (for sign-in or for linking another provider from Settings), the browser
  writes a one-time return marker in `sessionStorage`; on the callback
  load to `/#/onboarding`—and only when that load carries and clears the
  marker, never when a `#pair=` link is waiting—a paired browser that is
  `in` (either at boot or once a `pending` log upload settles to `in`)
  goes straight to `/#/groups` after sign-in or `/#/settings` after
  linking, without starting a new pairing. When a link started from
  Settings returns with `?auth=failed`, Settings shows once that linking
  failed. An ordinary reload of
  `/#/onboarding` (such as adding another computer from "My computers")
  has no marker and stays on onboarding.
- **First sign-in of a person who has devices**: step 3 answers `bind`,
  and the browser asks before it sends `acct.bind` with the owner's log.
- **First sign-in of a new person**: step 3 answers `new`. The browser
  writes entry 1 of its own log and binds; its first computer is then
  added as in section B.

## What each party ends up knowing

| Party | Knows |
| --- | --- |
| browser | its key; the owner's device log; signalling addresses of the owner's nodes |
| node | its key; the owner's device log |
| rendezvous | during pairing: a room id and two device ids; afterwards nothing |
| rendezvous with accounts | also: the account (name, handle, image), which person it is bound to, a copy of that person's device log, and when each of its devices was last connected (`contracts/account.md` section 9). No group and no content |
