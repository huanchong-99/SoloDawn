### 2026-12-22 · deviation · A browser that opens a pairing link does not ask who added it to the log

- Symptom: found by reading, not tried with a real node. `planning/contracts/envelope.md` section 6 ("Adoption") lets a device adopt a log only when the `add` for it is signed by the device at the other end of the connection, and both are valid at the end of the log. The page offers a log for confirmation as soon as this browser is valid in it, whoever signed the entry, and also when the computer it is connected to is not in the log. The person still has to click "Trust this computer" under the name and fingerprint of that computer.
- Cause: `#onDevlog` (`web/src/lib/onboard.svelte.ts`) asks `log.valid(me)`. `DeviceLog.adopts` (`web/src/lib/devlog.ts`) is the rule of the contract and is used by the sign-in to an account only. The tests of the pairing have a third device sign the entry.
- Status: open.
