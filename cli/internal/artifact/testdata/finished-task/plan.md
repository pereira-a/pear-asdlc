---
task_id: finished-task
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete             # draft | complete
review: approved              # pending | approved
phases: 2
steps: 4
decisions_for_review: 1
created_at: 2026-12-19T10:00:00Z
model: claude-opus-5-5
---

# Plan: <task title>

<All text in ASD-STE100. Descriptive sentences: 25 words or fewer.
Steps: imperative, one instruction, 20 words or fewer.
Code names, paths and commands stay exactly as in the code.>

## Summary

<2-3 descriptive sentences: what the change does and where.>

## Approach

<Short description of the approach. Name the constraints it honors.>

Constraints honored: C-1, C-2.

## External sources

<Sources used to confirm APIs, versions, documentation or best practices.
Write "none" if the plan only uses patterns that exist in the repo.>

| ID  | Source | Version | Confirms |
|-----|--------|---------|----------|
| E-1 | <https://docs.example.com/retry> | 2.3 | `maxAttempts` default is 3. |

## Alternatives considered

| Alternative | Reason not chosen |
|-------------|-------------------|
| ... | ... |

## Decisions for review

| ID   | Decision | Proposal | Reason |
|------|----------|----------|----------|
| DR-1 | ... | ... | ... |

## Test plan

| ID  | Test | Location | Type | Proves |
|-----|------|----------|------|--------|
| T-1 | `retriesFailedOrder` | `src/test/kotlin/.../OrderConsumerTest.kt` | unit | AC-1 |

## Phases and steps

<Steps that are done stay as they are. A later plan version adds new
phases at the end, marked with the version: "P-3 (v2)".>

### P-1: <phase goal, short>

| Step | Instruction | Files | Serves |
|------|-------------|-------|--------|
| S-1 | Add the test `retriesFailedOrder` to `OrderConsumerTest`. | `src/test/kotlin/.../OrderConsumerTest.kt` | T-1 |
| S-2 | Create the class `RetryPolicy`. | `src/main/kotlin/.../RetryPolicy.kt` (NEW) | AC-1 |
| S-3 | Add the property `maxRetries` with the default value 3 to `OrderConsumerConfig`. | `src/main/kotlin/.../OrderConsumerConfig.kt` | AC-1, C-1 |

**Verify:** Run `./gradlew test --tests "*OrderConsumerTest"`.
**Expected result:** All tests pass.

### P-2: <phase goal, short>

<CAUTION lines go directly before the step they apply to.>

| Step | Instruction | Files | Serves |
|------|-------------|-------|--------|
| S-4 | ... | ... | ... |

**Verify:** ...
**Expected result:** ...

## Traceability

| AC   | Steps | Tests |
|------|-------|-------|
| AC-1 | S-1, S-2, S-3 | T-1 |
| AC-3 (removed) | S-7, S-8 (removal) | none |

## Do not change

| Item | Reason |
|------|--------|
| `OrderEvent` schema | C-1: the schema must stay backward compatible. |

## Not planned

<Changes that look useful but that the task or feedback did not ask for.
The user decides. Write "none" if empty.>

| Item | Reason |
|------|--------|
| none | |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial plan |
