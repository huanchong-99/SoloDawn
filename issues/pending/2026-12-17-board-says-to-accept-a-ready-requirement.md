### 2026-12-17 · deviation · the board says 「待验收」 for a requirement whose tasks are all final

- Symptom: in a real-model test of `bf128e918`, a requirement whose only task was done showed the stage pill 「待验收」 ("Ready" in English), although nothing waits for the person's acceptance.
- Cause: `web/src/messages/board.zh-CN.json:32` (`board.stage.ready`) kept the words of the review step that PR 606 removed. Stage `ready` means every task is final and the track's current step is Archive (`planning/contracts/board.md` 2.5 and 3.3): the secretary adds a closing task if one is needed, then posts the summary and archives.
- Status: resolved 2026-12-17 on branch `fix-small-ui`: 「待归档」 / "Ready to archive", for `ready` and the older `accepted` (`web/src/components/board/view.test.ts`); `docs/cookbook/board.md` and `web/design/README.md` (four track steps) follow.
