### 2026-12-04 · limitation · Pre-existing Stryker survivors in `web/src/lib/board.ts`

- Symptom: a whole-file Stryker run on `web/src/lib/board.ts` during PR #590 reported 979 mutants: 841 killed, 131 survived, 7 not covered (85.90%). The survivors lie outside the lines #590 changed, roughly lines 138-275 and 391-795 at that time.
- Cause: the existing tests of `board.ts` do not assert the behavior those mutants change. The gate counts the whole file, so the next change to `board.ts` will hit these survivors.
- Expected: tests that kill the survivors, or recorded equivalent mutants.
- Status: resolved in PR #610 (855 killed / 1 survived / 0 no coverage / 1 equivalent listed; 99.88%)
