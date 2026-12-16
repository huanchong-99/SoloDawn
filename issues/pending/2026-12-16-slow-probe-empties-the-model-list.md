### 2026-12-16 · limitation · a CLI that answers the model probe too late loses its model list for a while

- Symptom: seen once, on a computer whose load had risen to 26 on 12 cores. The background probe of DSH took longer than its 5 s, and the model field of every DSH member became an empty text field. The same steps on the idle computer took 0.6 s, twice.
- Cause: a probe that fails gives an empty list, for every CLI (`planning/contracts/step-3/drivers.md` section 10, "A CLI without a listing"), and `storeCache` (`internal/host/agents.go`) puts it in place of the last good one. It is asked again at the first `host.info` after 60 s, or by "Refresh the models".
- Status: open. To settle if it is seen again: keep the last list of a CLI whose version has not changed when a probe fails.
