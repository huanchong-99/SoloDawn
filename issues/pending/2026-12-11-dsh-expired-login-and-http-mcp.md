### 2026-12-11 · unverified · DSH ACP behaviour with an expired login, MCP over HTTP, and live usage_update

- Symptom: `dsh --profile acp` has not been captured with an expired account/API-key session, with an HTTP MCP server, or with a live `usage_update` token count during a real model turn.
- Cause: VM probes had no `DEEPSEEK_API_KEY` (capturing only the missing-key error) and the macOS probe used a signed-in desktop session with stdio MCP.
- Expected: Capture the exact error text for an expired login (confirming `dshAuthError` triggers `LoginInvalid`), verify live `usage_update` token counts, and verify HTTP MCP if ever needed.
- Status: open
