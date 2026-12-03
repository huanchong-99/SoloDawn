# Agent Note: Lessons are captured in the fixing PR; every handoff has a Lessons line

Status: implemented

## Problem

`.project-standard` places durable lesson capture in each task's finishing step (`.project-standard/ENTRY.md`, "Finishing", line 36; `.project-standard/workflows/maintain.md`, "Capture", lines 36–46) alongside `.project-standard/scripts/finish.py`. In SoloDawn's multi-agent workflow, however, the coordinator session changes no repository files, and implementing agents open pull requests from worktrees without running `finish.py` because `finish.py` executes the entire local `merge` stage (`gate.py --stage merge`, including full Go and web suites, coverage, and mutation). Because neither role reached the standard's `Finishing` step during routine pull-request work, non-obvious lessons discovered on 2026-12-02 and 2026-12-03 went unrecorded until the owner asked why lessons were not being captured as work progressed.

## Decision

Decided on 2026-12-03 by the coordinator (the main session), acting under the owner's written delegation, after the owner asked why lessons were not being captured during ongoing work.

The standing lesson-capture rule for every task is:

1. **Every handoff includes a `Lessons` line.** Each task handoff explicitly states either `Lessons: none` or `Lesson candidate: <summary>`.
2. **Qualifying lessons ship in the fixing pull request.** Any verified, non-obvious problem whose loss would plausibly cause recurrence, material risk, or substantial rediscovery (`.project-standard/workflows/maintain.md`, "Capture") goes into **the same pull request** under `docs/solutions/`, following `.project-standard/templates/lessons.md` and updating an existing owner lesson on the same problem instead of adding a second file.
3. **Reviewers check the `Lessons` line.** Pull-request reviewers verify that the handoff includes the `Lessons` line and that any qualifying lesson was captured in the pull request (or appropriately marked `Lessons: none`).
4. **Pre-release-candidate sweep.** Before cutting each release candidate, a sweep checks recent handoffs and [`issues.md`](../../../../issues.md) entries to catch any qualifying lesson that was missed.

## Alternatives considered

- **Run `finish.py` in every implementing worktree.** Rejected: `finish.py` runs the full `merge` stage locally (full suites, coverage, and mutation), which duplicates CI or conflicts with local execution constraints (such as avoiding local browser runs on a macOS desktop driven by agents), so implementing agents do not run it per pull request.
- **Rely only on periodic batch documentation PRs when someone remembers.** Rejected: deferred batching caused the 2026-12-02 and 2026-12-03 capture gap that prompted the owner's question, and separates lesson authoring from the primary logs, line numbers, and reviewer of the fixing pull request. The pre-`rc` sweep stays as a backstop rather than the primary mechanism.

## Consequences

- Qualifying lessons are written and reviewed while the primary evidence (logs, file:line references, and reproduction checks) is fresh in the fixing pull request.
- Routine or self-explanatory tasks add only `Lessons: none` to the handoff, preserving `.project-standard/workflows/maintain.md`'s bar against turning every completed task into noise under `docs/solutions/`.
- Adding or updating a Markdown file under `docs/solutions/` inside a pull request adds no extra pull-request CI jobs (`.github/workflows/changes.yml` skips `docs/*` on pull requests; see [`.github/workflows/changes.yml`](../../../../.github/workflows/changes.yml)).
- `.project-standard`'s `ENTRY.md` and `finish.py` remain unmodified; this workflow rule supplies the capture trigger that implementing worktrees otherwise bypass.

## Verification

- Verified `.project-standard/ENTRY.md` ("Finishing", lines 31–37), `.project-standard/workflows/maintain.md` ("Capture", lines 36–46), and `.project-standard/scripts/finish.py` (invoking `hook.finish_checks` for the `merge` stage).
- Verified `.github/workflows/changes.yml` skips `docs/*` on pull requests (`planning/* | docs/* | issues.md`).
- Verified the 2026-12-03 batch of lessons and decision records passes `python3 .project-standard/scripts/check.py` (`0 violation(s)`).
