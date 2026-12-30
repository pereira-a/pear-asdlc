---
task_id: failed-task
phase: implement
version: 1
based_on_plan_version: 1
status: failed
gate: fail
branch: feat/failed-task
base_commit: a1b2c3d
commits: []
steps_total: 1
steps_done: 0
deviations: 1
created_at: 2026-12-20T10:00:00Z
model: test
---

# Implement: failed-task

## Summary

The implementation stopped before the gate passed.

## Phase verification

| Phase | Command | Result | Attempts | Commit |
|-------|---------|--------|----------|--------|
| P-1 | `go test ./internal/artifact` | fail | 3 | |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Format | `golangci-lint fmt ./...` | 0 | no changes |
| Tests | `go test ./...` | 1 | failing test |

## Deviations

| ID | Step | What happened | Needed |
|----|------|---------------|--------|
| DV-1 | S-1 | The parser did not compile. | Fix the import in the parser. |
