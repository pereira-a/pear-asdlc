---
task_id: PROJ-123
phase: verify
version: 1
based_on_plan_version: 1
based_on_implement_version: 1
status: complete             # draft | complete
verdict: GO                  # GO | NO_GO | SKIPPED
skipped_by:                  # user, only when verdict is SKIPPED
skip_reason:                 # reason or "not given", only when SKIPPED
returns_to:                  # ingest | plan | implement, only when verdict is NO_GO
blockers: 0
no_go_count: 0               # NO_GO verdicts in a row for this plan version, 0 for GO and SKIPPED
notes: 1
verified_commit: f7a8b9c
created_at: 2026-12-19T10:00:00Z
model: claude-opus-5-5
---

# Verify: <task title>

## Summary

<2-3 sentences: the verdict and the main reason for it.
For a skip: "Verification skipped by the user." and nothing else below
except the changelog.>

## Gate (re-run)

| Check | Command | Exit code | Result | Matches implement.md |
|-------|---------|-----------|--------|----------------------|
| Format | `./gradlew ktlintCheck` | 0 | no issues | yes |
| Lint | `./gradlew detekt` | 0 | no issues | yes |
| Tests | `./gradlew test` | 0 | 214 passed | yes |

## Acceptance criteria

| AC   | Verdict | Test | Code | Notes |
|------|---------|------|------|-------|
| AC-1 | met | `OrderConsumerTest.retriesFailedOrder` (passes) | `src/main/kotlin/.../OrderConsumer.kt:57` | |

<Verdict: met | partial | not met. For a removed AC: gone | not gone>

## Plan adherence

- **Steps:** <all done / list missing steps>
- **Unplanned files:** <none / list with reason (by feedback, deviation, user review, none)>
- **Do not change items:** <untouched / list>
- **Off-limits paths:** <untouched / list>

## Constraints

| ID  | Verdict | Evidence |
|-----|---------|----------|
| C-1 | honored | `OrderEvent` schema unchanged in the diff |

## Weakened checks

<"none found", or the list with path:line.>

## Conventions

<"none found", or the list with path:line.>

## Findings

| ID  | Severity | Finding | Evidence | Returns to |
|-----|----------|---------|----------|------------|
| V-1 | note | Log message differs from the format used in `PaymentClient` | `OrderConsumer.kt:61` | pear-implement |

<Severity: blocker | note>

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial verification |
