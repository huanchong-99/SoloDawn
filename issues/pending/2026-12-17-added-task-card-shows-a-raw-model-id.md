### 2026-12-17 · bug · the card of a task the secretary added shows the model's raw id

- Symptom: in a real-model test of `bf128e918`, the card 「秘书加了个小任务」 read `deepseek-account/deepseek-flash · low`, while the brief and the member cards name the same model "DeepSeek V4 Flash · DeepSeek 账号".
- Cause: `addedLevel` in `web/src/components/summary/SummaryCard.svelte:38` joined the summary's `model` as sent; it did not look the model up among what the AI offers, as `MemberModel` and the brief's tasks do since PR 626.
- Status: resolved 2026-12-17 on branch `fix-small-ui`: `offeredName` (`web/src/components/model/model.ts`) names one model from `offeredModels`, and the summary card, `MemberModel` and `MemberPanel` use it; a model the AI does not offer, or a task now held by a person, shows as sent (`web/src/components/summary/summary.test.ts`).
