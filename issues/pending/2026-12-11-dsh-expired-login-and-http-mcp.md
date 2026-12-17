### 2026-12-11 · unverified · DSH with an expired account sign-in, with MCP over HTTP, and its live token counts

- Symptom: `dsh --profile acp` has not been run with an expired or revoked account sign-in, or with an HTTP MCP server. `usage_update` was measured (2026-12-16): it is DSH's own estimate of the context in use, not the tokens of a turn.
- Cause: a real account is needed for the first; the node's own MCP server is on stdio, so the second has no user. DSH gives no token counts of a turn over ACP.
- Expected: the text of an expired account sign-in reaches `dshAuthError`. Its texts for a signed-out account are known from DSH's source and covered; what DeepSeek's account service answers to an expired token is not. A refused API key is settled: `LoginInvalid`, with the text that users report from DeepSeek's API, scripted in `TestDSHLive`.
- Status: open for the expired account sign-in. Since 2026-12-17 a member can use an account sign-in, so the text of an expired one matters: until it is known, such a turn may be reported as failed and not as a sign-in problem. Without any sign-in the model list is empty, which the pages show.
