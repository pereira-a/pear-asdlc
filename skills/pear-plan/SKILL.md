---
name: pear-plan
description: Third phase of the agentic SDLC pipeline. Reads the ingest and research outputs and writes an implementation plan in small, verifiable steps, written in ASD-STE100 Simplified Technical English, to .agents/work/{task-id}/plan.md. The plan waits for human review. Use after pear-research passes, or to revise a plan after review feedback.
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
- On a re-run: the user's review feedback, in chat.

## Output

- `.agents/work/<task-id>/plan.md`, built from `assets/plan.md`,
  written in ASD-STE100 (see `references/ste100.md`).
- A short report: approach, phase and step counts, decisions for review.

A new or changed plan always has `review: pending`. Only the user approves.
Without `pear`, the user sets `review: approved` in `plan.md` by hand.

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
7. **Something to do.** Only if `plan.md` exists and is complete: the
   ingest or research `version` is newer than the plan is based on, or
   the user gave feedback. If not, say that `plan.md` is
   current and ask for feedback.

## Steps

1. **Load the inputs.** Read all of `ingest.md` and `research.md`.
   Record their versions in `based_on_ingest_version` and
   `based_on_research_version`. If `implement.md` exists, read its step
   log and deviations.

2. **Set the version.** On a first run, set `version: 1`.
   If `plan.md` already exists, this is a re-run:
   - **Inputs changed** (`based_on_ingest_version` is older than
     `ingest.md` `version`, or `based_on_research_version` is older than
     `research.md` `version`): update the plan for what changed, keep
     all IDs, never renumber, increment `version`, set
     `review: pending`, and add a changelog entry that names the changed
     ACs and the new steps.
   - **Approval:** change nothing. Say that the user approves in `pear`.
   - **Feedback:** apply it, keep all IDs, never renumber, increment
     `version`, set `review: pending`, and add a changelog entry.
     - Quote the feedback verbatim in the changelog entry.
     - Change only what the feedback names. Each changed step names
       the part of the feedback it comes from.
     - Put extra changes you think are useful under "Not planned".
       Do not add them to the steps.
     - If the feedback contradicts the task, stop and report it.

   **If code exists** (`implement.md` has steps that are `done`), the
   plan stays cumulative. It always describes the whole task:
   - Never edit, move or delete a step that is `done`. To change or undo
     its result, add a new step.
   - Put new steps in new phases after the last phase. Mark the phase
     with the plan version, for example `P-3 (v2)`.
   - You can change or delete a step that is not `done`. Never use its
     ID again.

3. **Check external sources.** Search the web when the plan depends on
   facts that the repo and research do not prove. Search when:
   - the plan uses a library, framework, tool or API that the code
     does not use yet, or uses it in a new way;
   - you are not sure of a signature, option, default, limit or
     behavior, or it can change between versions;
   - the task is a known problem type (retries, pagination, migrations,
     auth, caching, concurrency) with established patterns or recipes;
   - a security, performance or compatibility risk is in research.

   How to search:
   - Use the web search and fetch tools in this session. If none are
     available, list the open questions as assumptions in the report.
   - Get the versions from the lockfile or build file first. Read the
     documentation for those versions.
   - Prefer primary sources: official docs, specs, changelogs,
     migration guides, source code. Use blogs, recipe books and Q&A
     sites only for patterns, and confirm them in a primary source.
   - Fetch the page and read it. Do not rely on search snippets.
   - Record each source you use as E-n in "External sources": URL,
     version, and the fact it confirms. Cite E-n in the steps it
     affects.

   Limits:
   - Repo conventions, `AGENTS.md` and research constraints win over
     external advice. If a source says the project approach is wrong,
     record it as a DR-n. Do not change the approach on your own.
   - Do not use external advice to add work outside the scope. Put it
     under "Not planned".
   - Skip the search when the plan only repeats patterns that already
     exist in the repo. Write "none" in "External sources".

4. **Choose the approach.** Use the patterns and constraints from
   research. Name each constraint (C-n) the approach honors.
   - If two approaches are reasonable, record both under
     "Alternatives considered" and state why you chose one.
   - If the choice needs a human (cost, product behavior, risk),
     record it as a decision for review (DR-n). Give your proposal.

5. **Write the test plan first.** Each `active` AC gets at least one test (T-n):
   name, location, type, and the AC it proves. Keep the IDs of tests
   for a `removed` AC and mark them `removed`. Use the framework,
   locations and commands from research. Follow the testing strategy
   in `AGENTS.md`, including test file names and locations.

6. **Break the work into phases and steps.**
   - A phase (P-n) is a group of steps that ends in a state you can
     verify. Each phase has one verify command and its expected result.
   - A step (S-n) is one instruction for one change. Name the exact
     files. Cite the AC, T-n or C-n that the step serves.
   - Verify every path and symbol with a read or search in this session.
     Research can be out of date. Mark files the plan creates as `NEW`.
   - Before you plan a new helper or type, search the code for one that
     already does the job. Name in the step what already exists and why
     the new one is needed.
   - Verify every external API, option and config key that a step uses
     against the code or an E-n source. Do not plan from memory.
   - Put a test step before the code step that makes the test pass.
   - For a `removed` AC that is implemented, add steps that remove its
     code and its tests. Keep what an `active` AC also needs.
     If it is not implemented, it needs no steps.
   - Number steps across the whole plan (S-1, S-2, ...), not per phase.
   - If the plan has more than 20 steps that are not `done`, add a decision for review:
     split the task or continue.

7. **List what must not change.** Files, APIs, schemas or behavior
   that the implementation must leave as they are, with the reason.

8. **Write in ASD-STE100.** Read `references/ste100.md` and apply it
   to all text in the plan. Code names, paths, commands and IDs stay
   exactly as they are in the code.

9. **Self-check.** Fix and re-check if any item fails:
   - [ ] Every `active` AC has at least one step and at least one test
   - [ ] Every `removed` AC that is implemented has removal steps
   - [ ] Every step that is `done` in `implement.md` is unchanged
   - [ ] Every step names its files and cites an AC, T-n or C-n
   - [ ] Every new helper or type names what already exists and why it
         does not fit
   - [ ] Every phase has a verify command and an expected result
   - [ ] Every high-risk assumption and risk from research is
         handled by a step or listed for review
   - [ ] Every step: one instruction, imperative, 20 words or fewer
   - [ ] Every description sentence: 25 words or fewer
   - [ ] No "should", "could", "may", "might" or "would" in steps
   - [ ] Every path exists in the repo, or is marked `NEW`
   - [ ] Names used in later steps match the names defined in earlier steps
   - [ ] Every external API, option or version fact is in the code or
         has an E-n source that matches the project version
   - [ ] No plan failure from the Rules appears anywhere
   - [ ] `review: pending`

10. **Report and stop.** Give the approach in one or two sentences,
   the phase and step counts, each DR-n with your proposal, and the
   external sources that changed the plan.
   Ask the user to review. Do not start the implementation.

## Rules

- Do not change code. This phase only writes `plan.md`.
- Do not run tests, builds or verify commands. Read, search,
  `git log`, web search and web fetch are allowed. Results that need execution belong to the
  implement phase.
- Do not change acceptance criteria, scope or research findings.
  A disagreement is a decision for review.
- Do not plan work outside the scope in `ingest.md`.
- Keep changes minimal. Plan only what the task requires.
- Never plan changes to paths that `AGENTS.md` marks as off-limits.
- Every step must be possible to do without guessing. If a step needs
  a choice, make the choice in the plan or make it a DR-n.
- Never set `review: approved`. No model approves a plan.
- Never write these plan failures:
  - `TBD`, `TODO`, "implement later"
  - "handle edge cases" or "add validation" with no concrete change
  - "write tests" without the test file and the test cases
  - a path that does not exist and is not marked `NEW`
  - a type or function that no step defines and the code does not have
