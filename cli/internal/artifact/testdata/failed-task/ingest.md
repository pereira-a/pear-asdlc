---
task_id: failed-task
phase: ingest
version: 1
source: file:spec.md
status: complete
gate: block
open_questions: 2
blocking_questions: 1
assumptions: 1
created_at: 2026-12-20T10:00:00Z
model: test
---

# Ingest: failed-task

## Summary

The ingest of the failed task waits for an answer.

## Dependencies and blockers

| ID | Depends on | Status | Blocking |
|----|------------|--------|----------|
| D-1 | Core task | in progress | yes |

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| Q-1 | Which schema version is mandatory? | yes | PO |
| Q-2 | Which name does the option use? | no | user |

## Assumptions

| ID | Assumption | Risk if wrong |
|----|------------|---------------|
| A-1 | The schema does not change. | high |
