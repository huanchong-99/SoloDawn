### 2026-12-22 · limitation · The unit tests of `internal/host` take more than twice as long on Windows, up to Go's ten minutes

- Symptom: `internal/host` in the unit jobs of eight push runs of `Backend` on `main`, all of 2026-12-22:

  | Commit | Run | Windows | macOS | Linux |
  | --- | --- | --- | --- | --- |
  | `e0c6d2e56` | [51005300215](https://github.com/huanchong-99/SoloDawn/actions/runs/51005300215) | 452.9 s | 192.0 s | 176.6 s |
  | `18ac3bf47` | [51017543924](https://github.com/huanchong-99/SoloDawn/actions/runs/51017543924) | 593.5 s | cancelled | 218.7 s |
  | `0da0c5d99` | [51022742636](https://github.com/huanchong-99/SoloDawn/actions/runs/51022742636) | 561.4 s | cancelled | 233.9 s |
  | `f80fe5df6` | [51036833905](https://github.com/huanchong-99/SoloDawn/actions/runs/51036833905) | 347.3 s | 240.9 s | 223.1 s |
  | `308e0d52d` | [51036970041](https://github.com/huanchong-99/SoloDawn/actions/runs/51036970041) | 479.5 s | cancelled | 239.1 s |
  | `d4af8f4d4` | [51044482280](https://github.com/huanchong-99/SoloDawn/actions/runs/51044482280) | 503.0 s | 248.4 s | 242.3 s |
  | `daf70ac00` | [51053805460](https://github.com/huanchong-99/SoloDawn/actions/runs/51053805460) | 555.4 s | 196.7 s | 236.8 s |
  | `fc2301618` | [51064438364](https://github.com/huanchong-99/SoloDawn/actions/runs/51064438364) | 566.3 s | 257.3 s | 250.8 s |

- What it could do: `go test` ends a package after 10 minutes unless it is given a `-timeout`, and the job `unit-windows` in `.github/workflows/backend.yml` gave none. The run of `18ac3bf47` was 6.5 s from a red `main`. Since this change the job gives `-timeout 20m`; the job itself may take 25 minutes.
- Cause: not known, not looked into. The time also varies much from run to run on Windows: two that started within a minute took 347 s and 480 s, and the branch of this change took 308 s (run 51088016687).
- Status: open
