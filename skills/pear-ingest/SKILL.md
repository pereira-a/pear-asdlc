---
name: pear-ingest
description: First phase of the agentic SDLC pipeline. Resolves a task ID, reads the task (tracker issue or spec document), extracts acceptance criteria, scope, dependencies and gaps, and writes .agents/work/{task-id}/ingest.md with a pass/block gate. Use when starting work on a new task, or when re-running ingest after open questions were answered.
metadata:
  pear_asdlc_phase: "ingest"
  next_phase: "pear-research"
---

# Ingest

Decide whether a task is ready, and capture WHAT must be done.
This phase does not design or implement.

## Input

One of:

- A task ID from an issue tracker (e.g. PROJ-123, #482).
- A spec or document (file path or pasted text).

## Output

- `.agents/work/<task-id>/ingest.md`, built from `assets/ingest.md`.
- For a spec or document: a verbatim copy in `.agents/work/<task-id>/spec.md`.
- A short report: task ID, gate result, blocking questions.

`gate: block` is a valid result, not a failure. Always write the artifact.

## Pre Flight

Run these checks in order before anything else. On the first failure,
stop, write nothing, and report:

    PRE-FLIGHT FAILED: <check>
    Reason: <what is missing or wrong>
    Needed: <what the user must provide or fix>

1. **Input given.** Exactly one task ID or one spec/document.
2. **Project root found.** A parent folder with `AGENTS.md` or `.git`.
   `.agents/work/` lives there.
3. **Template available.** `assets/ingest.md` exists in this skill.
   Never write the artifact from memory.
4. **Spec readable** (spec only). The file exists and is not empty,
   or the pasted text is not empty.
5. **Tracker reachable** (task ID only).
   - `AGENTS.md` states the tracker and how to access it. Do not guess.
   - That tool is available in this session. Do not fall back to another.
   - Fetching the task succeeds and returns content. Keep the result
     for step 2.
6. **Something to do.** Only if `ingest.md` exists and is complete: the
   task changed since the last run, or the user gave feedback. If not,
   say that `ingest.md` is current and ask for feedback.

## Steps

1. **Resolve the task ID.**
   - Tracker ID: use it unchanged.
   - Spec: create a semantic ID that names the change, in lowercase
     kebab-case (`a-z`, `0-9`, `-`), 2 to 4 words, max 40 characters.
     Example: `add-order-retry-policy`, not `spec-v2`.
   - If `.agents/work/<id>/` already exists:
     - same task (same `source`, or same `spec.md` content): re-run,
       reuse the ID.
     - different task: pick another semantic ID. Use a numeric suffix
       only if no meaningful name is left.

2. **Read the task.**
   - Tracker: the fetched task, all its comments, and its linked or
     related tasks.
   - Spec: the full document. If `spec.md` exists, compare the two with
     `diff` first. If they differ, or `spec.md` does not exist, copy the
     document to `spec.md` with `cp`. Write `spec.md` yourself only for
     pasted text.
   - Both: docs, specs and pages the task links to or names.

3. **Set the version.** On a first run, set `version: 1`.
   If `ingest.md` already exists, this is a re-run. Update it:
   - apply the user's chat feedback (answers, corrections)
   - compare the acceptance criteria with the task. An AC with no
     status (older artifact) is `active`.
     - same text: keep the ID
     - changed text: set the old AC to `removed`, and add the new
       text as a new AC with a new ID
     - not in the task any more: set it to `removed`
     - new in the task: add it with a new ID
   - never delete a `removed` AC and never use its ID again
   - keep all IDs, never renumber, mark answered questions resolved
   - increment `version` and add a changelog entry: feedback summary,
     what changed, and what was not applied and why.

4. **Fill the template.** Fill every section of `assets/ingest.md`.
   Use "none" or "not stated" instead of leaving a section empty.
   - Summary: 2-3 sentences in your own words. If you cannot write it,
     add a blocking question.
   - Acceptance criteria: verbatim. Do not rephrase, merge or split.
     Not testable = no observable result or no threshold ("fast",
     "robust"). No criteria at all = blocking question. Never invent one.
   - Out of scope: only what the task states.
   - Dependencies: linked tasks, services, teams, feature flags, infra.
     Mark each as blocking or not.

5. **Classify every gap.** A gap is a **blocking question** if its answer
   could change:
   - an acceptance criterion or the scope
   - a public API, event schema, data contract or migration
   - behavior that users or other teams depend on

   Otherwise it may be an **assumption**, with reason and risk.
   When unsure, make it a question.

6. **Set the gate.** `gate: block` if any question is blocking, any `active`
   AC is not testable, or any blocking dependency is unresolved. Otherwise
   `pass`. Frontmatter counts must match the tables.

7. **Self-check.** Fix and re-check if any item fails:
   - [ ] Folder name matches the task ID from step 1
   - [ ] `source` is filled in
   - [ ] Every AC is verbatim and has an ID and a status
   - [ ] The `active` ACs are exactly the ACs in the task
   - [ ] No empty sections
   - [ ] No solution, design or code anywhere
   - [ ] Counts and gate match the tables and step 6

8. **Report and stop.**
   - `pass`: task ID, assumptions, next phase `pear-research`.
   - `block`: blocking questions and who can answer them.
   Do not start the next phase.

## Rules

- Do not explore the source code. That is the research phase.
- Do not propose solutions. "Hints for research" are pointers
  (components, keywords, docs), never decisions.
- Every gap is a written question or assumption. Never fill one silently.
- Do not edit the task source (tracker issue or document).
