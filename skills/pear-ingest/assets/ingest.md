---
task_id: PROJ-123
task_title: "Add a retry to the order consumer"
phase: ingest
version: 1
source: jira:PROJ-123        # or file:path/to/task.md
status: complete             # draft | complete
gate: pass                   # pass | block
open_questions: 0
blocking_questions: 0
assumptions: 0
created_at: 2026-12-18T10:00:00Z
model: claude-sonnet-5-5
---

# Ingest: <task title>

## Summary

<2-3 sentences in your own words: what changes and why.
If you can't write this, the task is not ready.>

## Acceptance criteria

<Copied verbatim from the task. Do not rephrase.
Status: active | removed. A changed AC is a new ID, and the old one is removed.>

| ID   | Criterion (verbatim) | Status | Testable | Note |
|------|----------------------|--------|----------|------|
| AC-1 | ...                  | active | yes      |      |
| AC-2 | ...                  | active | no       | "fast enough" has no threshold, see Q-1 |

## Scope

**In scope:**
- ...

**Out of scope:**
- <stated in the task, or "not stated">

## Referenced material

| Source | What was taken from it |
|--------|------------------------|
| <link or path> | ... |

## Dependencies and blockers

| ID  | Depends on | Type | Status | Blocking |
|-----|------------|------|--------|----------|
| D-1 | PROJ-118 (schema change) | task | in progress | yes |

## Open questions

| ID  | Question | Blocking | Who can answer |
|-----|----------|----------|----------------|
| Q-1 | What latency counts as "fast enough" for AC-2? | yes | PO |

## Assumptions

<Only for non-blocking gaps. Each one gets reviewed at plan review.>

| ID  | Assumption | Why | Risk if wrong |
|-----|------------|-----|---------------|
| A-1 | ... | ... | low / medium / high |

## Hints for research

<Components, services, keywords or docs worth looking at.
Pointers only, no design decisions.>
- ...

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial ingest |
