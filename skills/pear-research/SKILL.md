---
name: pear-research
description: Second phase of the agentic SDLC pipeline. Reads the ingest output, maps each acceptance criterion to the codebase, and documents relevant code, patterns to follow, tests, and constraints from ADRs, docs and code, with evidence. Writes .agents/work/{task-id}/research.md with a pass/block gate. Use after pear-ingest passes, or when re-running research after feedback.
metadata:
  pear_asdlc_phase: "research"
  previous_phase: "pear-ingest"
  next_phase: "pear-plan"
---

# Research

Document WHERE the task lands in the codebase and WHICH constraints apply.
Describe the system as it is. This phase does not design, plan or implement.

## Input

- A task ID with an existing `.agents/work/<task-id>/ingest.md`.

## Output

- `.agents/work/<task-id>/research.md`, built from `assets/research.md`.
- A short report: task ID, gate result, key constraints, new blocking questions.

`gate: block` is a valid result, not a failure. Always write the artifact.

## Pre Flight

Run these checks in order before anything else. On the first failure,
stop, write nothing, and report:

    PRE-FLIGHT FAILED: <check>
    Reason: <what is missing or wrong>
    Needed: <what the user must provide or fix>

1. **Task ID given.** If not, list the folders in `.agents/work/` and ask.
2. **Project root found.** A parent folder with `AGENTS.md` or `.git`.
3. **Template available.** `assets/research.md` exists in this skill.
   Never write the artifact from memory.
4. **Ingest exists.** `.agents/work/<task-id>/ingest.md` exists.
5. **Ingest passed.** Its frontmatter has `status: complete` and
   `gate: pass`. If it is `block`, name the open blocking questions.
6. **Something to do.** Only if `research.md` exists and is complete:
   the ingest `version` is newer than `based_on_ingest_version`, or the
   user gave feedback. If not, say that `research.md` is current and ask
   for feedback.
7. **Task branch checked out.** Only if `implement.md` exists: the
   research must describe the code that this task already changed.
   If another branch is checked out, check out the `branch` in
   `implement.md`. If uncommitted changes prevent it, fail.

## Steps

1. **Load the ingest.** Read acceptance criteria, scope, assumptions,
   dependencies and hints for research. Record the ingest `version`
   in `based_on_ingest_version`.

2. **Set the version.** On a first run, set `version: 1`.
   If `research.md` already exists, this is a re-run. Update it:
   - apply the user's chat feedback
   - keep all IDs, never renumber
   - increment `version` and add a changelog entry: feedback summary,
     what changed, and what was not applied and why.

3. **Read project guidance.** `AGENTS.md`, `README`, `CONTRIBUTING`,
   and ADRs (`docs/adr/`, `docs/decisions/`, `adr/` or as `AGENTS.md`
   points). If the projects follow MADR format prioritize reading only
   the `Context` and `Decision Outcome` sections (read everything else
   as needed only). Record only points relevant to this task.

4. **Locate the code.** Start from the hints and AC keywords. Search,
   find entry points, and follow the flow through the code.
   - For each AC: which components and files are involved, and how
     they behave today. A new feature with no existing code is fine:
     record where similar things live instead.
   - If the task already changed the code, that code is part of the
     behavior today. Name the ACs that are already implemented.
   - For each `removed` AC: the code and tests that implement it, and
     which of them an `active` AC also needs. Write "not implemented"
     if there are none.
   - If a sub-agent tool is available, use it for broad searches and
     keep only its conclusions.

5. **Find patterns to follow.** Existing code that does something
   similar (same kind of endpoint, consumer, job, config). Record
   one example per pattern with `path:line`.

6. **Map the tests.** Test framework, where tests for the touched
   components live, the exact commands to run them, and which
   touched areas have no tests.

7. **Collect constraints.** Rules the change must honor: ADR decisions,
   `AGENTS.md` conventions, public APIs, event schemas, data contracts,
   backward compatibility, performance or security rules.
   Every constraint needs a source (`path:line` or document section).
   No source = not a constraint. Write it as a question instead.

8. **Check the ingest assumptions.** For each A-n: confirmed,
   contradicted or unverified, with evidence.

9. **Record risks and questions.**
   - Risks (R-n): what the code shows that could go wrong.
   - Questions (RQ-n): use the ingest rule. A question is blocking if
     its answer could change an AC, the scope, a public API, an event
     schema, a data contract or a migration, or behavior others depend on.

10. **Set the gate.** `gate: block` if any RQ is blocking, or any
    assumption with risk `high` is contradicted. Otherwise `pass`.
    Frontmatter counts must match the tables.

11. **Self-check.** Fix and re-check if any item fails:
    - [ ] Every AC from ingest appears in the AC map
    - [ ] Every path and `path:line` exists
    - [ ] Every constraint has a source
    - [ ] Every ingest assumption has a status
    - [ ] No solution, design or plan anywhere
    - [ ] Counts and gate match the tables and step 10

12. **Report and stop.**
    - `pass`: task ID, key constraints, next phase `pear-plan`.
    - `block`: blocking questions, contradicted assumptions, and who
      can answer them. Say if ingest must re-run first.
    Do not start the next phase.

## Rules

- Read only, except for the checkout in Pre Flight. Never change code, config or the ingest artifact.
- Describe what is, not what should be. No improvements, no solutions,
  no "we could". Planning is the next phase.
- Every claim about the code points to a `path:line`. Do not describe
  code you did not read.
- Do not change acceptance criteria or scope. A disagreement with the
  ingest is a question.
- Link to code instead of pasting it. Quote at most a few lines when
  the exact wording matters (a signature, a schema field).
