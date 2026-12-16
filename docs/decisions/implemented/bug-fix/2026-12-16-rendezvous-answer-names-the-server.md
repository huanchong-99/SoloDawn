# Agent Note: The answer to a rendezvous challenge names the server

Status: implemented

## Problem

A device signs in to a rendezvous by signing the nonce of its `challenge`. Up to v3.0.0-rc.16 the
signature covered `"solodawn/rv/1\n"` and the nonce, and nothing that names the server. A server a
device connects to could therefore pass on the nonce of another server and be signed in there as
that device ([issues.md](../../../../issues.md), 2026-11-20). It never read or changed what two
devices say to each other, which is signed and encrypted end to end. But it took the place of the
device's own connection, saw who signals the device and when, and could spend its relay quota; on a
service with accounts it also got the person's device list and login requests.

## Decision

The signature covers `"solodawn/rv/2\n"`, the host the device dialled, `"\n"` and the nonce
([rendezvous](../../../../planning/contracts/rendezvous.md) 2.1). The device takes the host from its
own URL, never from what the server says, so an answer is of use only at the server it dialled.

A server accepts only names it knows by itself. With `--domain` that is the domain. Without one, as
on every node, it is `localhost`, `127.0.0.1`, the address at which the connection reached it, and
the name of its computer with and without `.local`, because a node answers there too.

The change goes out in three steps, so that no device loses its connection to the official
rendezvous:

1. A server of this version says `named` in its `challenge` and accepts both forms. A node gives the
   new one, except to the official rendezvous while that one does not say `named`: TLS proves that
   it is the official one that asks. A browser always gives the new one, as its page comes from the
   server it signs in to.
2. The official rendezvous is updated with the release that holds this change.
3. The final v3.0.0 has neither the old form nor the exception. The
   [release guide](../../../cookbook/release.md) has this as a step before its tag. `named` stays in
   the `challenge`, since the release candidates of step 1 look for it.

The coordinator, to whom the owner has delegated the project's decisions, approved this design on
2026-12-16.

## Alternatives considered

**Read the server's name from the `Host` header.** It needs no list of names and no `--domain`. But
whoever opens the connection writes that header: the server in the middle would send its own name,
and the answer would fit.

**Bind the answer to the TLS connection, or pin a key of each server.** A browser gives a page
neither the TLS connection's key material nor the certificate, and a node's own address has no TLS.

**Send both signatures, or the old one to every server that does not say `named`.** Every device
would keep working with every server. The server in the middle would use the old signature, or leave
`named` out to get it, and nothing would be gained before the last old device is gone.

**Sign the port as well.** Two servers at one host on two ports would be told apart. They belong to
one operator, and a port that is forwarded to another one would be refused.

## Consequences

A device of this version cannot be signed in anywhere by a server that passes on a challenge. A
device up to v3.0.0-rc.16 stays as exposed as before: every server still accepts its answer until
step 3, and after it that device has to be updated to sign in.

A node of this version is refused by a self-hosted rendezvous up to v3.0.0-rc.16, and by another
node of that age whose address it uses, until those are updated; it keeps trying. A page of this version
that a node serves on `localhost` does without the official rendezvous until that one is updated.

A server that devices reach by a DNS name, or through a translated address, must be started with
`--domain`. Putting the port of a node behind a `wss://` address no longer makes it a rendezvous; a
node that was paired by such an address cannot sign in there, and no command changes the address of
a paired node.
