### 2026-12-23 · limitation · Two account frames are not sent to a connection that comes later

- Symptom: a browser that is removed while its connection to the account service is away, with its page left open, is told nothing by the service when the connection returns; it learns it at its next page load. And a device that the copy did not hold when it sent `acct`, and that brings its log itself afterwards, is not shown a sign-in that is waiting for a confirmation until its next `acct`; a new request it is shown.
- Cause: the service sends a `revoke` to the connections of the person from before the entry only, and after an `acct` it sends the log only to a device that is valid in the copy (`internal/rendezvous/devlog.go`, `spread` and `hello`). An open `login` is sent after an `acct` and when it is made, not when a device becomes valid. Both were tried against the service with a test that was not kept. The nodes and homes refuse a removed device whatever it was told.
- Status: open
