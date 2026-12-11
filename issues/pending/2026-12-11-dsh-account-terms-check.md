### 2026-12-11 · unverified · DeepSeek terms check for launching DSH under account sign-in

- Symptom: `DriverCaps["dsh"].Accounts` is restricted to `["api_key"]` even though DSH's desktop app exposes account-signed-in models (`deepseek-account`) through `dsh --profile acp`.
- Cause: DeepSeek Terms of Use (updated 2026-03-27, section 3.5) prohibit automated setups without explicitly permitting another program to start DSH under the user's account sign-in (`planning/contracts/step-3/drivers.md` section 2).
- Expected: Re-check if DeepSeek publishes terms or harness-specific guidance explicitly allowing third-party automation under account sign-in; only then widen `Accounts`.
- Status: open
