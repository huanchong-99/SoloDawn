### 2026-12-17 · bug · The acceptance suite leaves a 9.5 MB fake DSH build in the system temp folder on every run

- Symptom: 19 `solodawn-fake-dsh-*` folders (177 MB) piled up in the system temp folder.
- Cause: `ensureFakeDSH` (`features/host_dsh_test.go:34-49`) built the fake DSH into `os.MkdirTemp("", "solodawn-fake-dsh-")` and nothing removed the folder.
- Status: resolved in branch `fix/temp-leaks`: the build goes into `t.TempDir()` of the test of the whole suite (`ensureFakeDSH(t)`), which Go removes when the suite ends. The 10 empty `solodawn-server-profiles-*` folders (`features/host_server_profiles_test.go:16`) all date from 03:35:06-07 on 12-06 and 12-11, none from the six days after; the scenario clean-up already removes that folder, so they are leftovers of a run that was killed while building, and nothing was changed for them. `solodawn-dsh-acc-` (`features/host_dsh_test.go:68`) is removed by the scenario clean-up, and no such folder exists.
