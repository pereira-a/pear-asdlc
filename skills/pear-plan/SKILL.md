---
name: pear-plan
description: Third phase of the agentic SDLC pipeline. Reads the ingest and research outputs and writes an implementation plan in small, verifiable steps, written in ASD-STE100 Simplified Technical English, to .agents/work/{task-id}/plan.md. The plan waits for human review. Use after pear-research passes, to revise a plan after review feedback, or to record plan approval.
metadata:
  pear_asdlc_phase: "plan"
  previous_phase: "pear-research"
  next_phase: "pear-implement"
---

# Plan

Decide HOW to implement the task, in small steps that an agent can follow
without interpretation. The plan stops at human review. It does not implement.

## Input

- A task ID with `ingest.md` and `research.md` in `.agents/work/<task-id>/`.
- On a re-run: the user's review feedback or approval, in chat.

## Output

- `.agents/work/<task-id>/plan.md`, built from `assets/plan.md`,
  written in ASD-STE100 (see `references/ste100.md`).
- A short report: approach, phase and step counts, decisions for review.

A new or changed plan always has `review: pending`. Only the user approves.

## Pre Flight

Run these checks in order before anything else. On the first failure,
stop, write nothing, and report:

    PRE-FLIGHT FAILED: <check>
    Reason: <what is missing or wrong>
    Needed: <what the user must provide or fix>

1. **Task ID given.** If not, list the folders in `.agents/work/` and ask.
2. **Project root found.** A parent folder with `AGENTS.md` or `.git`.
3. **Skill files available.** `assets/plan.md` and `references/ste100.md`
   exist in this skill. Never write the plan from memory.
4. **Inputs exist.** `ingest.md` and `research.md` exist for the task.
5. **Inputs passed.** Both have `status: complete` and `gate: pass`.
6. **Inputs in sync.** The `version` in `ingest.md` equals
   `based_on_ingest_version` in `research.md`. If not, research must
   re-run first.

## Steps

1. **Load the inputs.** Read all of `ingest.md` and `research.md`.
   Record their versions in `based_on_ingest_version` and
   `based_on_research_version`.

2. **Set the version.** On a first run, set `version: 1`.
   If `plan.md` already exists, this is a re-run:
   - **Approval only** ("approved", "LGTM"): set `review: approved`,
     add a changelog entry, and stop. Change nothing else.
   - **Feedback:** apply it, keep all IDs, never renumber, increment
     `version`, set `review: pending`, and add a changelog entry.
     - Quote the feedback verbatim in the changelog entry.
     - Change only what the feedback names. Each changed step names
       the part of the feedback it comes from.
     - Put extra changes you think are useful under "Not planned".
       Do not add them to the steps.
     - If the feedback contradicts the task, stop and report it.

3. **Choose the approach.** Use the patterns and constraints from
   research. Name each constraint (C-n) the approach honors.
   - If two approaches are reasonable, record both under
     "Alternatives considered" and state why you chose one.
   - If the choice needs a human (cost, product behavior, risk),
     record it as a decision for review (DR-n). Give your proposal.

4. **Write the test plan first.** Each AC gets at least one test (T-n):
   name, location, type, and the AC it proves. Use the framework,
   locations and commands from research. Follow the testing strategy
   in `AGENTS.md`, including test file names and locations.

5. **Break the work into phases and steps.**
   - A phase (P-n) is a group of steps that ends in a state you can
     verify. Each phase has one verify command and its expected result.
   - A step (S-n) is one instruction for one change. Name the exact
     files. Cite the AC, T-n or C-n that the step serves.
   - Verify every path and symbol with a read or search in this session.
     Research can be out of date. Mark files the plan creates as `NEW`.
   - Put a test step before the code step that makes the test pass.
   - Number steps across the whole plan (S-1, S-2, ...), not per phase.
   - If the plan has more than 20 steps, add a decision for review:
     split the task or continue.

6. **List what must not change.** Files, APIs, schemas or behavior
   that the implementation must leave as they are, with the reason.

7. **Write in ASD-STE100.** Read `references/ste100.md` and apply it
   to all text in the plan. Code names, paths, commands and IDs stay
   exactly as they are in the code.

8. **Self-check.** Fix and re-check if any item fails:
   - [ ] Every AC has at least one step and at least one test
   - [ ] Every step names its files and cites an AC, T-n or C-n
   - [ ] Every phase has a verify command and an expected result
   - [ ] Every high-risk assumption and risk from research is
         handled by a step or listed for review
   - [ ] Every step: one instruction, imperative, 20 words or fewer
   - [ ] Every description sentence: 25 words or fewer
   - [ ] No "should", "could", "may", "might" or "would" in steps
   - [ ] Every path exists in the repo, or is marked `NEW`
   - [ ] Names used in later steps match the names defined in earlier steps
   - [ ] No plan failure from the Rules appears anywhere
   - [ ] `review: pending` unless this run only recorded approval

9. **Report and stop.** Give the approach in one or two sentences,
   the phase and step counts, and each DR-n with your proposal.
   Ask the user to review. Do not start the implementation.

## Rules

- Do not change code. This phase only writes `plan.md`.
- Do not run tests, builds or verify commands. Read, search and
  `git log` are allowed. Results that need execution belong to the
  implement phase.
- Do not change acceptance criteria, scope or research findings.
  A disagreement is a decision for review.
- Do not plan work outside the scope in `ingest.md`.
- Keep changes minimal. Plan only what the task requires.
- Never plan changes to paths that `AGENTS.md` marks as off-limits.
- Every step must be possible to do without guessing. If a step needs
  a choice, make the choice in the plan or make it a DR-n.
- Never set `review: approved` unless the user approved in this chat.
- Never write these plan failures:
  - `TBD`, `TODO`, "implement later"
  - "handle edge cases" or "add validation" with no concrete change
  - "write tests" without the test file and the test cases
  - a path that does not exist and is not marked `NEW`
  - a type or function that no step defines and the code does not have
