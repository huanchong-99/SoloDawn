### 2026-12-11 · unverified · DeepSeek terms check for launching DSH under account sign-in

- Symptom: `DriverCaps["dsh"].Accounts` is restricted to `["api_key"]` even though DSH's desktop app exposes account-signed-in models (`deepseek-account`) through `dsh --profile acp`.
- Cause: no terms of DeepSeek say whether another program may start DSH under the user's account sign-in. Read again on 2026-12-16 (`planning/contracts/step-3/drivers.md` section 8): the DeepSeek Harness Terms of Use (updated 2026-09-20) are silent about it, and whether section 3.5(3) of the general Terms of Use covers DSH is not said. An API key of the user's own is fine under the Open Platform terms.
- Expected: widen `Accounts` only when DeepSeek publishes terms or an answer that allows it.
- Status: resolved by the owner's decision of 2026-12-17 (`docs/decisions/implemented/feature/2026-12-17-dsh-any-sign-in.md`): how DSH is signed in is its own matter, and the models of an account are offered like the others. `Accounts` stays `["api_key"]` for what that type means in a group. The terms still say nothing about it.
