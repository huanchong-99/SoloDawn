# Agent Note: rc.16 changes are built as a front-end demo first, and the back end after the owner's review

Status: implemented

## Problem

The rc.16 changes touch many screens. The order in which their front end and back end are built,
and when the owner reviews them, had to be set.

## Decision

Decided by the owner on 2026-12-03.

1. Each rc.16 change is first built as a front-end demo, with mock data, in the `?demo` simulation.
2. A fix guide over the demo points at each change, so the owner can find and review them.
3. The owner reviews the demo. Only then is the back end built.
4. Demo-only code (`web/features/sim/`) gets no robustness fixes.

On 2026-12-04 the owner approved the rc.16 front end, built in PRs #552, #553, #554, #555, #557,
#558 and #559 on the branch `preview/rc16-frontend`. The back end follows in separate pull requests.

## Alternatives considered

None were recorded.

## Consequences

- Until its back end lands, the rc.16 front end shows fields that only the demo provides; `issues.md`
  lists them (2026-12-04).
- Weaknesses found only in demo-only code are recorded in `issues.md` as accepted rather than fixed.
