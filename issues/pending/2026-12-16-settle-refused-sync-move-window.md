### 2026-12-16 · bug · Narrow window between `settleRefusedSync` home check and `leaveGroup`

- Symptom: If a group moves to a new home (`RecordHome`) in the narrow window after `settleRefusedSync` (`internal/host/home_moved.go`) checks `d.groupHome(group) != device` and before `leaveGroup` runs, `leaveGroup` drops the new home's group state, saved home, rows, and the group's AI sessions until the next invitation or sync.
- Cause: `settleRefusedSync` checks `d.groupHome(group)` under `d.mu` and then calls `leaveGroup`, which acquires `d.mu` again inside `d.forget(group)` and tears down the group's sessions, saved home, and cached rows unconditionally.
- Status: open, accepted: closing the full window requires coordinating `leaveGroup`'s store and session teardown with `RecordHome` across locks, which is disproportionate to a rare two-instruction race that self-recovers on the next invitation or sync.
