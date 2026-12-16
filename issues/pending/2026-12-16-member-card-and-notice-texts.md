### 2026-12-16 · bug · Texts about an AI that were raw, or true for one CLI only

- Symptom: (1) the member card of a colleague's AI showed the raw id of its model; (2) "No quota reported yet" stood on the card of an AI whose CLI never reports any; (3) the hint of the model field was "e.g. opus" for every CLI; (4) a turn that failed because a prepaid account was empty said only that it crashed, followed by the service's English text.
- Cause: (1) `MemberPanel.svelte` and `MemberModel.svelte` looked the name up in `host.info`, which a person has for their own computers only, and not in the `offers` of the member row as the brief card does; (2) and (3) the texts were written for one CLI; (4) `web/src/lib/system.ts` recognised only a refused model.
- Status: resolved by the pull request that adds this file. The client has no list of CLIs (`planning/contracts/step-3/drivers.md` section 6), so (2) and (3) are worded to be true for each of them.
