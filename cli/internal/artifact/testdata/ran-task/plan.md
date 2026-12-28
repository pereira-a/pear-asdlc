---
task_id: ran-task
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
phases: 3
steps: 5
decisions_for_review: 1
created_at: 2026-12-20T10:00:00Z
model: test
---

# Plan: ran-task

## Summary

The plan summary for the fixture.

## Approach

The first paragraph of the approach.

| Key | Value |
|-----|-------|
| one | two |

```text
## Example
code line
```

### Detail: one

More text.

### Detail: two

Final text.

## Decisions for review

| ID | Decision | Proposal | Reason |
|----|----------|----------|--------|
| DR-1 (decided) | Which store does the task use? | Use the existing store. | The team already operates it. |
| DR-2 | Keep the old data? | Decided: yes, keep it. | The migration is out of scope. |
| DR-3 | Which output format do you want? | Plain text. | It is readable in logs. |

## Phases and steps

Text before the phases.

### P-2: Draw the view

| Step | Instruction | Files | Serves |
|------|-------------|-------|--------|
| S-2 | Add the view. | `view.go` | AC-2 |
| S-1 | Add the text helper. | `text.go` | AC-1 |

- A list item between tables.

### P-1: Read the data

| Step | Instruction |
|------|-------------|
| S-3 | Read a document. |
| S-4 | Read the items. |

Text between the tables.

### P-3 (v2): Write the documentation

| Step | Instruction |
|------|-------------|
| S-5 | Describe the gates. |

## Not planned

| Item | Reason |
|------|--------|
| Sort the items | The task does not ask for it. |
