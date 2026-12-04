---
description: "Release notes prepared for v3.0.0-rc.16 (2026-12-04): Google and GitHub accounts, how the secretary decides, self-hosting flags, security fixes, and protocol v5 upgrade order."
kind: tutorial
---
# Release notes: `v3.0.0-rc.16`, accounts and the secretary

Prepared for v3.0.0-rc.16 (2026-12-04). This page covers accounts, the secretary's new decision and task-choice flow, self-hosting options, security fixes, and the protocol advance from `v` 4 to `v` 5.

## Overview

On the official service (`https://app.solodawn.ai`), people sign in with **Google** or **GitHub** to find their computers from a new browser, manage devices, and invite colleagues by account. The account is for convenience only; device keys and the signed device log still hold all authority, and the server never stores chats, groups, tasks, notes, or code.

Inside a group, the **secretary** now recommends whether to hold a design meeting, picks each task's model, thinking level, and review method for one-step confirmation, takes working-AI decision cards first, and reports tasks it adds itself.

This release advances the data-channel protocol from `v` 4 to `v` 5. Every node and every browser must be updated together.

---

## What is new

- **Accounts.**
  - **Google and GitHub sign-in.** On the official service, signing in with Google or GitHub is required. On a self-hosted rendezvous server, accounts are optional and off by default.
  - **Add a browser by signing in.** Signing in on a new browser displays a two-digit number (and device fingerprint); an already signed-in browser picks the matching number from three choices to add the new browser to the signed device log.
  - **"My devices" and device removal.** You can remove a device from your device list, revoking its access to your computers and groups. The last valid device cannot be removed.
  - **Two kinds of sign-out.** You can sign out of the account only (leaving the browser in your device log so it keeps reaching your computers), or sign out and remove this device (revoking it, signing out, and clearing its local key and device list).
  - **Recovery when no device is at hand.** If no signed-in browser is available to confirm a sign-in, you can bring a browser back from a computer with `solodawn pair-browser`, or start over if no valid device remains.
  - **Invitation by account and avatars.** Admins can look up a colleague by their exact Google address or GitHub login (no partial search) to invite them to a group; member rows show each person's account avatar and handle. Accepting an invitation by person waits up to 30 seconds and can be cancelled while waiting; ignoring an invitation persists until the invitation expires; a second browser of the same person that is already in the group joins without sending a second `join`.
  - **Sign-in reminders.** When a new browser requests sign-in, a computer that hosts one of your groups sends a Web Push reminder (`login`) to your subscribed browsers that are not open.
- **The secretary decides.**
  - **Meeting recommendation.** A design-meeting card shows the secretary's recommendation (`start` or `skip`) and a one-line reason, with no preset choice; a person still decides.
  - **Per-task model, thinking level, review method, and reason.** Each task in a brief carries a model, thinking level, review method, and reason (chosen from available models). The person can adjust them and confirms once to start the tasks.
  - **Secretary thinking level.** A group can set a dedicated thinking level for the secretary's coordination turns, while keeping each AI's own member setting for main-line mentions.
  - **Decision cards go to the secretary first.** When a working AI asks for a decision and the secretary is online (and its owner has authority to answer), the card starts in `asked` for the secretary. The secretary can settle it or refer it with an opinion; if the secretary does not answer within 5 minutes, the home hands the card to people automatically. A person can answer at any time.
  - **Added tasks are reported.** Tasks the secretary adds on its own start without confirmation and post a report in the main line showing what was added and with which model, thinking level, and reason.
- **Self-hosting.**
  - `solodawn rendezvous` gains `--accounts` and `--oauth` to turn the built-in account service on, and `--relay-terminal` to allow interactive terminal takeover over a self-hosted relay. On the official service (`app.solodawn.ai`), interactive terminal takeover remains direct-only and is never relayed. See [Self-host a rendezvous and protect it](self-hosting.md).
- **Privacy page.**
  - The official service serves a standalone privacy page at [`https://app.solodawn.ai/privacy.html`](https://app.solodawn.ai/privacy.html) (`/privacy.html`).

---

## Security fixes

Review during this release closed several security issues, among them:

- **Invitations end when the person enters or is removed.** Pending invitations for a person are cleared as soon as they join the group or are removed.
- **A replayed join no longer triggers admission.** Replaying a previous join message cannot admit a device again.
- **A secretary-settled card is never a person's approval.** A decision card settled by the secretary cannot be accepted as a human approval on the group board.
- **Remote text can no longer imitate headers in AI turns.** Single-line remote fields are cut to one line and carried multi-line text is escaped so remote content cannot forge SoloDawn turn headers.
- **Revoking a device no longer signs out another account's sessions.** Revoking a device ends only that device's sessions on its own account.
- **The number of pending sign-ins is capped.** Pending sign-in requests are bounded so unconfirmed requests cannot grow without limit.
- **The sign-in state cookie uses the `__Host-` prefix.** The sign-in state cookie is bound to the exact HTTPS host and root path.

---

## Upgrade and compatibility (protocol `v` 5)

- **Protocol `v` 5.** Nodes and the web client must be updated together. An `rc.15` node (`v` 4) cannot connect to an `rc.16` web client (`v` 5), and an `rc.16` node cannot connect to an `rc.15` web client: mismatched protocol versions are refused on handshake (`version`).
- **Upgrade order.** Update your nodes first, then reload the web client. If you run a self-hosted rendezvous server, update it to `v3.0.0-rc.16` as well so browsers loading the client from it receive the `v` 5 web build.
- **Existing data.** Existing groups, messages, tasks, notes, pairings, and devices are kept without a migration.

The update commands are in [install.md](../../install.md#update).
