---
task_id: ran-task
phase: ingest
version: 1
source: file:spec.md
status: complete
gate: pass
open_questions: 1
blocking_questions: 0
assumptions: 2
created_at: 2026-12-20T10:00:00Z
model: test
---

# Ingest: ran-task

## Summary

The fixture has the differences of a task that ran with pear.

## Dependencies and blockers

| ID | Depends on | Status | Blocking |
|----|------------|--------|----------|
| D-1 | Core task | done | no, see A-1 |

## Open questions

| ID | Question | Blocking | Who can answer | Resolution |
|----|----------|----------|----------------|------------|
| Q-1 | Does the old API stay? | no, resolved | user | Keep it |
| Q-2 | Which default do you want? | no | PO | |

## Assumptions

Placeholder text above the table.

| ID | Assumption | Why | Risk if wrong |
|----|------------|-----|---------------|
| A-1 | The parser handles `a|b` tokens safely. | The tokens occur in the input. | low |
| A-2 | The input has a long description that repeats one sentence many times to be longer than four hundred characters in a single table cell, because the real artifacts have long cells and the tests must prove that wrapping and reading keep the complete text of every cell with no cut and with no error, and the sentence repeats again to make sure that the cell is longer than four hundred characters in total. | The real artifacts have long cells. | medium |
