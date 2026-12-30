---
name: pear-verify
description: Fifth phase of the agentic SDLC pipeline. An independent agent checks the implementation against the task, the approved plan, the research constraints and AGENTS.md conventions, re-runs the gate itself, and writes a GO or NO_GO verdict with evidence to .agents/work/{task-id}/verify.md. Can also record a skip when the user asks for one. Use after pear-implement completes, or to re-verify after fixes.
metadata:
  pear_asdlc_phase: "verify"
  previous_phase: "pear-implement"
  next_phase: "human-review"
---

# Verify

Decide, with evidence, whether the implementation does what the task asked
and nothing it should not. This phase judges. It does not fix.

## Input

- A task ID with a completed `implement.md` in `.agents/work/<task-id>/`.
- Optional: an explicit request from the user to skip verification,
  with an optional reason.
- Optional: a statement from the user that they reviewed the branch.

## Output

- `.agents/work/<task-id>/verify.md`, built from `assets/verify.md`,
  with `verdict: GO`, `NO_GO` or `SKIPPED`.
- A short report: verdict, blockers, and the phase each blocker returns to.

`NO_GO` is a valid result, not a failure. Always write the artifact.

## Pre Flight

Run these checks in order before anything else. On the first failure,
stop, write nothing, and report:

    PRE-FLIGHT FAILED: <check>
    Reason: <what is missing or wrong>
    Needed: <what the user must provide or fix>

1. **Task ID given.** If not, list the folders in `.agents/work/` and ask.
2. **Project root found.** A parent folder with `AGENTS.md` or `.git`.
3. **Template available.** `assets/verify.md` exists in this skill.
4. **Implementation complete.** `implement.md` exists with
   `status: complete` and `gate: pass`.
5. **Inputs in sync.** `plan.md` has `review: approved`, and its `version`
   equals `based_on_plan_version` in `implement.md`.
6. **Independent context.** This conversation did not run the
   implementation. If it did, stop: verification needs a new session.
7. **Branch ready.** The branch in `implement.md` is checked out and
   `git status` shows no uncommitted changes.

## Skip

Only when the user asks for it in this chat. Never decide to skip yourself.

1. Run Pre Flight checks 1 to 5.
2. Fill the frontmatter of `assets/verify.md` with `verdict: SKIPPED`,
   `skipped_by: user`, `no_go_count: 0` and the reason, or "not given".
3. Write "Verification skipped by the user." in the Summary.
   Leave the check sections out. Add the changelog entry.
4. Report the skip and stop.

## Steps

1. **Load the inputs.** If `verify.md` exists, first note its `no_go_count` and its
   `based_on_plan_version`. Step 11 needs these old values. Read:
   - `ingest.md`: acceptance criteria (verbatim), their status, and scope
   - `research.md`: constraints (C-n)
   - `plan.md`: steps, test plan and "Do not change" items
   - `implement.md`: branch, `base_commit`, `commits`, step log, deviations
   - `AGENTS.md`: conventions and off-limits paths

   Record the plan and implement versions in the frontmatter.

2. **Set the version.** On a first run, set `version: 1`. On a re-run
   after fixes, keep all finding IDs, increment `version`, and add a
   changelog entry.

3. **Read the change.** Run `git diff <base_commit>..HEAD`. Read every
   changed file around the changed lines. Record `verified_commit`.

4. **Re-run the gate yourself.** Run the formatter in check mode only,
   then the linter, then the full test command. Record each command,
   exit code and result. Compare with the gate in `implement.md`.
   A difference is a blocker.

5. **Check each acceptance criterion.** For each `active` AC: `met`, `partial`
   or `not met`, with evidence. Evidence is a test that proves the AC
   and passes, plus the code at `path:line`. Read the test: it must
   check the AC behavior, not only run the code.
   For each `removed` AC: `gone` or `not gone`. Search for the code and
   tests that implemented it. Code that an `active` AC needs can stay.

6. **Check the plan.** Every step is done or has a recorded deviation.
   Every changed file is in the plan, or is marked "by feedback" or as
   a deviation. After a user review, accept an unplanned file that no
   commit in `commits` changed. Mark it "user review". No "Do not
   change" item and no off-limits path changed.

7. **Check the constraints.** For each C-n from research: `honored` or
   `violated`, with evidence.

8. **Check for weakened checks.** Search the diff for removed or
   loosened assertions, skipped or disabled tests, lint suppressions,
   and changes to CI or build configuration. A test that a plan step
   removes or changes for a `removed` AC is not a weakened check.

9. **Check the conventions.** Code style, naming, test file names and
   locations, and commit messages, as `AGENTS.md` defines them.
   Also search the diff for `TODO`, `FIXME`, debug output and
   commented-out code.

10. **Classify the findings.** Each finding (V-n) is a `blocker` or a
    `note`, with evidence and the phase it returns to.
    A **blocker** is any of these:
    - an `active` AC is `partial` or `not met`
    - a `removed` AC is `not gone`
    - a constraint is violated
    - the gate fails, or differs from `implement.md`
    - a check was weakened
    - a "Do not change" item or an off-limits path changed, unless step 6
      accepts the file (then it is a `note`)
    - a change outside the plan with no recorded reason

    Without `commits`, the author is unknown. An unplanned change with
    no recorded reason is then a blocker.

    A `note` is duplicated logic that an existing helper would remove,
    or any other finding that is not a blocker.

11. **Set the verdict.** `NO_GO` if there is at least one blocker.
    Otherwise `GO`. For `NO_GO`, set `returns_to` to the earliest phase
    that a blocker returns to: `ingest`, then `plan`, then `implement`.
    Leave it empty for `GO` and `SKIPPED`.
    Set `no_go_count`: 0 for `GO`. For `NO_GO`, the old `no_go_count` plus 1
    if the old `based_on_plan_version` equals the plan `version`.
    Otherwise 1. An old file without the field counts as 0.

12. **Self-check.** Fix and re-check if any item fails:
    - [ ] Every AC has a verdict and evidence
    - [ ] Every constraint has a verdict and evidence
    - [ ] Every finding has a `path:line` or a command
    - [ ] The gate was re-run, not copied from `implement.md`
    - [ ] Verdict, `returns_to` and counts match the findings
    - [ ] `no_go_count` follows step 11

13. **Report and stop.**
    - `GO`: the verdict, the notes, and the next step: human review.
    - `NO_GO`: each blocker and the phase it returns to:
      `pear-implement` for code, `pear-plan` for the approach,
      `pear-ingest` for unclear requirements.

## Rules

- Read only. Do not change code, tests, config or any artifact other
  than `verify.md`. Do not commit.
- Do not trust `implement.md`. Check every claim against the code and
  the commands you ran.
- Judge against the task, the plan, the constraints and `AGENTS.md`.
  A personal style preference is a `note`, never a `blocker`.
- Every finding needs evidence. No evidence, no finding.
- Use only the artifacts and the code. Do not use the conversation
  that produced the implementation.
