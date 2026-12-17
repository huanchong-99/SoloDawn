### 2026-12-17 · deviation · the pairing page says an account type is always chosen

- Symptom: step 4 of the pairing page said 「接上以后选好账号类型，再按页面提示继续」, but since PR 629 an AI whose CLI has one account type is not asked; "The status on the right" was also wrong on a phone, where the status stands below the steps.
- Cause: `pairing.howto.4.body` in `web/src/messages/pairing.zh-CN.json:34` and `web/src/messages/pairing.en.json:34` predates PR 629.
- Status: resolved 2026-12-17 on branch `fix-small-ui`: 「连接状态会自己更新。接上以后按页面提示继续：只有能选几种账号类型的 AI，页面才会问你选哪种。」 and the English to match (`web/src/components/pairing/status.test.ts`).
