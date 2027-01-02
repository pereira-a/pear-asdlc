---
task_id: PROJ-123
phase: implement
version: 1
based_on_plan_version: 1
status: complete             # in_progress | complete | failed
gate: pass                   # pass | fail | not_run
branch: feature/PROJ-123
base_commit: a1b2c3d
base_branch: main             # optional, branch the task started from
commits: [d4e5f6a]           # commits that pear-implement made, [] when none
steps_total: 4
steps_done: 4
deviations: 0
created_at: 2026-12-19T10:00:00Z
model: claude-sonnet-5-5
---

# Implement: <task title>

## Summary

<2-3 sentences: what was implemented, the gate result, and any open
deviation.>

## Step log

| Step | Status | Files changed | Notes |
|------|--------|---------------|-------|
| S-1 | done | `src/test/kotlin/.../OrderConsumerTest.kt` | |
| S-2 | done | `src/main/kotlin/.../RetryPolicy.kt` (new) | |
| S-3 | pending | | |

<Status: pending | done | deviation>

## Tests: red to green

| Test | Failed first (red) | Passes (green) |
|------|--------------------|----------------|
| T-1 `retriesFailedOrder` | `expected 3 attempts but was 1` | P-1 verify |
| T-3 `exportsOrders` | removed (AC-3) | not applicable |

## Phase verification

| Phase | Command | Result | Attempts | Commit |
|-------|---------|--------|----------|--------|
| P-1 | `./gradlew test --tests "*OrderConsumerTest"` | pass | 1 | `d4e5f6a` |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Format | `./gradlew ktlintFormat` | 0 | no changes |
| Lint | `./gradlew ktlintCheck` | 0 | no issues |
| Tests | `./gradlew test` | 0 | 214 passed |

<Use "not configured" when the project has no formatter or linter.>

## Changed files vs plan

| File | In plan |
|------|---------|
| `src/main/kotlin/.../RetryPolicy.kt` | yes (S-2, NEW) |

<In plan: yes (step) | by feedback (v2) | no, see DV-n>

## Deviations

| ID   | Step | What happened | Needed |
|------|------|---------------|--------|
| none | | | |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial implementation |
