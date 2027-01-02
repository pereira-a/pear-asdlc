---
name: pear-implement
description: Fourth phase of the agentic SDLC pipeline. Executes an approved plan step by step with test-first ordering, verifies each phase, runs the formatter, linter and test gate, and logs progress and evidence to .agents/work/{task-id}/implement.md. Use after pear-plan is approved, to resume an interrupted implementation, or to apply fixes after feedback.
metadata:
  pear_asdlc_phase: "implement"
  previous_phase: "pear-plan"
  next_phase: "pear-verify"
---

# Implement

Execute the approved plan exactly, and prove each result with a command.
This phase follows the plan. It does not redesign it.

## Input

- A task ID with an approved `plan.md` in `.agents/work/<task-id>/`.
- On a re-run: the user's feedback in chat, a newer approved plan
  version, or nothing (resume).

## Output

- Code changes on one branch for the whole task, with one local commit
  per phase, plus one for feedback or for changes from the gate.
- `.agents/work/<task-id>/implement.md`, built from `assets/implement.md`.
- A short report: steps done, gate result, deviations.

## Pre Flight

Run these checks in order before any change. On the first failure,
stop, change nothing, and report:

    PRE-FLIGHT FAILED: <check>
    Reason: <what is missing or wrong>
    Needed: <what the user must provide or fix>

1. **Task ID given.** If not, list the folders in `.agents/work/` and ask.
2. **Project root found.** A parent folder with `AGENTS.md` or `.git`.
3. **Template available.** `assets/implement.md` exists in this skill.
4. **Plan approved.** `plan.md` exists and has `review: approved`.
5. **Inputs in sync.** In `plan.md`, `based_on_ingest_version` equals the
   `version` in `ingest.md`, and `based_on_research_version` equals the
   `version` in `research.md`.
6. **Working tree clean.** `git status` shows no uncommitted changes.
   Exception: `implement.md` has `status: in_progress` or `failed`.
   The changes can then be unfinished work of this task.
7. **Gate commands known.** `AGENTS.md` or the research Tests section
   gives the test command. Record format and lint commands, or
   "not configured" if the project has none.
8. **Baseline green.** On a first run, and on a plan change after a
   complete implementation (on the branch in `implement.md`), the test
   command passes before any change. A failing baseline makes new
   failures impossible to judge.

## Steps

1. **Load the inputs.** Read `plan.md` completely. Read the constraints
   and the Tests section of `research.md`. If `implement.md` exists, read
   it, and compare its `based_on_plan_version` with the plan `version`.

2. **Set up or resume.**
   - **First run:** set `version: 1`. Create one branch for the whole
     task, named by `AGENTS.md` conventions, or `feature/<task-id>` if
     none. Record `branch`, `base_commit`, `based_on_plan_version` and
     `commits: []`. If the prompt names a start branch, record it as
     `base_branch` and keep it on later runs.
   - **Any other run:** check out the branch in `implement.md`.
     Never create a new branch. Keep `base_commit`, the step log, the
     existing commits and `commits`.
   - **Plan changed** (the plan `version` is newer than
     `based_on_plan_version`):
     - If a step that is `done` in the log is missing from the plan,
       stop: the plan must keep it.
     - Update the log: add the new steps as `pending`, and delete the
       rows that are not `done` and not in the plan any more.
     - Update `steps_total` and `steps_done`, increment `version`, set
       `based_on_plan_version`, `status: in_progress` and
       `gate: not_run`, and add a changelog entry. Save `implement.md`
       before you change code.
     - Run only the phases that have steps that are not `done`, and only
       those steps.
   - **Resume** (same plan version, no feedback): continue from the
     first step that is not `done`.
   - **Feedback:** if it changes the plan, stop: the plan must change
     first. Otherwise:
     - Quote it verbatim in the changelog, increment `version`, and set
       `status: in_progress` and `gate: not_run`. Save `implement.md`
       before you change code.
     - Change only what the feedback names. Mark a changed file that is
       not in the plan as "by feedback".
     - Continue with step 5. Step 6 commits the change.

3. **Execute each phase, step by step, in plan order.**
   - **Test step:** write the test. Run it. It must fail for the
     expected reason (red). Record the failure message.
     If it passes before the code exists, stop and record a deviation.
   - **Removal step** (it only deletes code or tests of a `removed` AC):
     delete only what the step names. There is no red test. Record a
     deleted test as `removed`.
   - **Code step:** make the change in the files the step names.
   - Changes that a step needs to compile (an import, a constructor
     argument) are part of that step. A change to a file the plan
     does not name is a deviation.
   - After each step of any type, mark it `done` in the log, with the
     files changed.

4. **Verify each phase.** Run the phase verify command. Compare with
   the expected result. Record the test that went from red to green.
   - On failure: fix inside the files of this phase and run again.
     Stop after 3 failed attempts.
   - On success: commit. Follow the commit format and limits in
     `AGENTS.md`. Choose the type and scope from what the phase changed,
     not from the task. If `AGENTS.md` defines no format, use
     `<task-id>: P-n <phase goal>`. Add the full hash to `commits` in
     `implement.md` immediately after the commit.
5. **Run the gate.** After the last phase, run in this order:
   formatter, linter, full test command. Record each command, its
   exit code and a one-line result. On failure: fix and run the full
   gate again. Stop after 3 failed attempts.

6. **Compare with the plan and commit.** Run `git diff --name-only <base_commit>`.
   Every changed file is in the plan, or is marked "by feedback".
   No "Do not change" item changed.
   Then commit what is not committed yet: feedback changes, and files
   that the formatter or a gate fix changed. Follow the commit format in
   `AGENTS.md`, or use `<task-id>: <what changed>` if it defines none.
   Do not make an empty commit. Add the full hash to `commits` in
   `implement.md` immediately after the commit.

7. **Self-check.** Fix and re-check if any item fails:
   - [ ] Every step is `done` or has a deviation
   - [ ] Every test step failed first, then passed (removal steps:
         the test no longer exists)
   - [ ] Every phase verify passed, and has a commit
   - [ ] Every subject in `git log --format=%s <base_commit>..HEAD`
         follows the commit format and limits in `AGENTS.md`
   - [ ] The gate passed, with commands and exit codes recorded
   - [ ] Only planned files changed, or files marked "by feedback"
   - [ ] `commits` contains each commit that this skill made, and no other commit
   - [ ] `git status` shows no uncommitted changes
   - [ ] No `TODO`, `FIXME` or commented-out code was added

8. **Report and stop.** Give the steps done, the gate result, the
   commits and any deviations. Name the next phase `pear-verify`.
   Do not push and do not open a pull request.

## Fail Loud

Stop at once, keep the work done so far, set `status: failed` in
`implement.md`, and report what failed, where, and what is needed:

- A step cannot be done as written (missing file, wrong name, the
  approach does not work). Record it as a deviation (DV-n).
- A test passes before its code exists.
- A phase verify or the gate fails 3 times.
- The work needs a change to a file the plan does not name.
- The work needs a change to a "Do not change" item or an off-limits path.

Never improvise around a failure. A change to the approach is a
plan change, and the plan needs human approval.

## Rules

- The plan is the source of truth. Do not add, remove or reorder steps.
- Never weaken a check to pass the gate: do not delete, skip or disable
  tests, loosen assertions, add lint suppressions, or change CI or
  build configuration. Only a plan step for a `removed` AC can delete or
  change its tests.
- Never claim a result without running the command. Every pass in the
  log has its command and exit code.
- Do not change `ingest.md`, `research.md` or `plan.md`.
- Do not push, open a pull request or change other branches.
- Never run a destructive or forced git command. This includes any
  `--force` or `-f` flag, `push --force-with-lease`, `reset --hard`,
  `clean -f`, `checkout -- .`, `restore .`, `stash drop`, `stash clear`,
  `branch -D`, `rebase`, `commit --amend` and `filter-branch`.
  If the work seems to need one, stop and ask the user.
- Keep changes minimal: only what the step requires. No refactors,
  renames or formatting outside the changed lines.
