# Agent Note: Accounts with Google and GitHub sign-in

Status: implemented

## Problem

Until rc.15 a person is a set of devices and nothing else: every computer and every browser has its
own key, and a person is the signed log of those devices
([envelope](../../../../planning/contracts/envelope.md), section 4). That left three things hard.

- A new browser or phone can be added only from a computer: someone runs `solodawn pair-browser`
  there, or asks an existing browser for a link, and opens that link on the new device
  ([pairing](../../../../planning/flows/pairing.md), section C). A browser that lost its key starts
  the same way ([risks](../../../../planning/risks.md), K-20).
- A person in a group has only the name they typed for that group. There is no image and nothing
  that says who they are elsewhere.
- A person is invited by a link or a code that has to be passed on outside the product
  ([people](../../../../planning/contracts/step-2/people.md), section 2).

The owner had expected accounts from the start. On 2026-12-03 he said that most people are used to
an account, and that signing in is simpler than finding a pairing link each time.

Accounts collide with rules the plan was built on: the server "stores nothing" (R-130, C-7), the
system works without the server (R-133), and "no accounts, no server-side identity"
([envelope](../../../../planning/contracts/envelope.md), section 7, as it stood). A self-hoster
would also have to register sign-in applications of their own.

## Decision

The contract is [`planning/contracts/account.md`](../../../../planning/contracts/account.md). The
owner's words below are translated from the Chinese of the coordinator's decision log, which is not
in the repository.

**What the owner decided (2026-12-03).**

1. **Google and GitHub, nothing else.** "I do want accounts: sign-in with a Google account and with
   a GitHub account." The three uses he confirmed: finding one's computers and groups again from a
   new browser or phone; showing a name and an image in a group; inviting a colleague by their
   account. The project's main site is to use the same account.
2. **The account is convenience; keys are authority.** The coordinator proposed this principle
   after explaining the collision above, and the owner adopted it (session-settled: user-approved).
   A sign-in alone operates no computer. A new device that signs in must be confirmed on a device
   that is already signed in, "like Google asking your phone", and that device adds it to the
   device log with its own key.
3. **The server stores only accounts and a copy of the device list.** The page says "only your
   account is stored, never your chats or your code".
4. **No special support for mainland China.** People there self-host. The owner pointed out that a
   Chinese interface does not mean a user in mainland China.
5. **Before it is confirmed, a new device sees only the person's computers and whether they are
   connected; the groups appear after.** Proposed by the coordinator and accepted (session-settled:
   user-approved — chosen over storing group names on the server: that would store one more thing
   than "only accounts").
6. **Removing a device is built now, with accounts.** Proposed by the coordinator and accepted
   (session-settled: user-approved — chosen over postponing it: "sign out and remove this device"
   and "remove" in the device list would otherwise delete a row on the server while the device
   kept operating the computers).
7. **On the official service, signing in is required.** The coordinator had proposed to keep it
   optional. The owner decided otherwise (session-settled: user-directed — chosen over an optional
   sign-in with a "pair with a key" link beside it): "If you do not sign in you cannot use it; if
   you want to use it without signing in, self-host. Since you use my server and my resources,
   sign in, and let me count the users."

**What the coordinator decided under the owner's delegation (2026-12-04).** The owner asked for the
whole feature to be built before he registers the two sign-in applications, so that only the
credentials are missing.

8. **Accounts are on only where the operator configured a provider.** The credentials are read from
   a file on the server. A service without them behaves as rc.15 does and asks nobody to sign in;
   with them, signing in is required. So the official service can run the new version before the
   credentials exist, and a self-hosted service never requires a sign-in unless its operator sets
   one up.
9. **The account part lives in the rendezvous program**, on the same host name and port, with a
   small database of its own.
10. **Both screens compute the confirmation number; the server takes no part.** The new device says
    its own time zone; the server looks up no location.
11. **The server stores no invitation.** An invitation by account is kept by the group's home, which
    tells the invited person's devices itself.
12. **After an independent review of the protocol (2026-12-04):** the service sends a person's
    device log and sign-in requests only to a device that itself names that person as its owner,
    because anyone can write another person's device key into a log of their own; binding the same
    person again can only append to the stored copy; a person is bound to one account; a session is
    pinned to the first device that signs under it.

## Alternatives considered

**An optional sign-in on the official service.** The coordinator's first proposal: sign-in first
and recommended, with "pair with a key instead" kept as a small link, so that R-133 and existing
users were untouched. The owner rejected it (decision 7): the official service spends his resources
and he wants to count its users. Pairing by key stays for self-hosted services and as the way back
when no signed-in device is at hand.

**Storing group names on the server**, so that a new device sees its groups before it is confirmed.
It lost to decision 3: the server would store something that is not an account.

**Postponing device removal**, showing it only in the demo and leaving "sign out" with one option.
It lost because the account screens would then promise a removal that removes nothing (decision 6).

**The server draws the number and guesses a location from the network address.** The first design
had both. The number moved to the two screens so that the server has less code and holds nothing
about it; the review then showed that this does not bind the server either, because it chooses the
request id, so the fingerprint on both screens is the defence
([account](../../../../planning/contracts/account.md), section 6). The location lost because it
needs a geolocation database, which has to be licensed or attributed and updated every month, and
a sign-in through a proxy defeats it as easily as a false time zone.

**The server keeps the invitation and delivers the notice.** Simpler, and one more thing stored. It
lost to decision 3.

**A separate small service for sign-in.** It lost for three reasons: the request "someone is
signing in" travels on the connections the person's devices already hold to the rendezvous; a
self-hoster keeps running one program; and port 443 of the host must reach the rendezvous directly,
for the relay over TLS and for certificate renewal, which leaves no place for a second listener.

**Merging two device logs under one account** was not considered as a choice: the rules of the log
do not allow it, and a computer belongs to one person. An account bound to one log can be moved to
another, never joined with it.

## Consequences

- **A compromised account service** can read every account's name, handle and image and each bound
  person's device names; show a signing-in browser a log of its choosing; replace the key in a
  sign-in request and choose a request id that gives the same number, so that only the fingerprint
  on both screens tells; refuse or delay requests; and answer a lookup with a person of its choice,
  so that an admin invites the wrong one. It cannot sign a log entry, so it cannot operate a
  computer, add or revoke a device by itself, read a chat, or change what a person shows in a
  group. This is the trust already placed in the rendezvous for invitations (R-140).
- **A stolen Google or GitHub account** shows the thief the person's computers and whether they are
  connected, lets them send sign-in requests that the person refuses, and lets them move the
  account to devices of their own, after which later invitations by account reach the thief. It
  does not let them operate a computer, enter a group, or use an invitation made before.
- **Finding people.** A lookup tells any signed-in person whether an exact Google address or GitHub
  login has an account here, and, with the presence the rendezvous already offers, whether that
  person's browsers are connected.
- **No limit by number of requests** on the account paths, and no filtering proxy in front of them:
  they share the listener of the relay, which must be reached directly. The protection is the
  connection limits of that listener, the checks at the boundary, and the fact that every lookup
  is made under a provider account.
- **The service now has state.** An operator with accounts backs up one file; losing it loses no
  group and no device, and everyone signs in and binds again.
- **Self-hosters** who want accounts register their own sign-in applications. Those who do not are
  unaffected.
- **Not built:** deleting an account from the product (the operator does it on request, and the
  privacy page says so); one sign-in shared with the main site; a sign-in provider reachable from
  mainland China.

## Verification

- Implemented across PR #561 (`planning/contracts/account.md` and wire shapes), PR #562 (`internal/store` account database), PR #563 (node account frames), PR #566 and PR #568 (`internal/rendezvous` account service), PR #571 (web `AccountService` and `/rv` wire), PR #574 (invitation by person and member account profile), PR #575 (self-hosting cookbook, README, architecture, and risks), PR #576 (`web/public/privacy.html`), PR #580 (login Web Push reminders), PR #581 (web invitations by person, avatars, account lookup, and live device list updates), and PR #582 (self-reported time zone block and sign-in failure states).
- With a provider configured, a person signs in, binds the account to their browser's existing devices, and signs in on a second browser of the same person without confirmation (PR #566, PR #568, PR #571).
- A browser belonging to nobody signs in, displays a two-digit number, and is added when a signed-in device picks that number; a wrong number or "not me" refuses it (PR #566, PR #571).
- Removing a device in "My devices" revokes it and updates the list live; the last valid device cannot be removed, and "Sign out and remove this device" revokes the browser itself (PR #563, PR #571, PR #581).
- A browser brought back with `solodawn pair-browser` signs in without a number once the node signs its `add` entry (PR #566, PR #571).
- An admin looks up a person by exact Google address or GitHub login, the person receives the invitation on their own device and joins, and member rows show the account image and mark (PR #566, PR #574, PR #581).
- Without a provider configured, `/auth/*` and `/api/*` answer 404, `ready` carries no `acct`, and the web client shows no account screen (PR #566, PR #571).
- The account database holds only the tables of [account](../../../../planning/contracts/account.md) section 9 and nothing about groups or content (PR #562).
