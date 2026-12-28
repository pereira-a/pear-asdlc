---
task_id: failed-task
phase: verify
version: 1
based_on_plan_version: 1
based_on_implement_version: 1
status: complete
verdict: NO_GO
returns_to: plan
blockers: 2
no_go_count: 1
notes: 1
created_at: 2026-12-20T10:00:00Z
model: test
---

# Verify: failed-task

## Summary

The verification found two blockers and one note.

## Acceptance criteria

| AC | Verdict | Notes |
|----|---------|-------|
| AC-1 | met | The parser passes. |
| AC-2 | partial | One case is missing. |
| AC-3 | not met | The command does not exist. |

## Findings

| ID | Severity | Finding | Evidence | Returns to |
|----|----------|---------|----------|------------|
| V-1 | blocker | The plan misses the import. | `plan.md:12` | plan |
| V-2 | blocker | The test does not cover the error. | `test log` | plan |
| V-3 | note | Rename the helper. | `helper.go:8` | plan |
