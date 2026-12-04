### 2026-12-04 · bug · `solodawn rendezvous` creates the account database readable by other local users

- Symptom: with accounts on, the SQLite file given to `--accounts` and its `-wal` and `-shm` files are created with the process umask. Under the usual umask 022 they are mode 0644, so any local user can read the account rows. A deployment that sets `UMask=0077` in its service manager is protected; a self-hosted server started without it is not.
- Cause: the rendezvous opens the account store through `store.OpenAccounts` (`internal/node/rendezvous.go:33`, `internal/store/accounts.go:25`), which calls `sql.Open("sqlite", path)` and sets no file mode and no umask. The node's private files do set a mode: the socket is bound under `syscall.Umask(0o077)` (`internal/node/socket_unix.go:51`), and the identity key and logs are written with 0600 (`internal/identity/key.go:41`, `internal/node/node.go:92`). The account database has no such step.
- Expected: the rendezvous creates the account database and its `-wal` and `-shm` files owner-only (0600), as the node does for its own private files, whatever the umask of the process.
- Status: open
