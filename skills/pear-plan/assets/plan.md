---
task_id: PROJ-123
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete             # draft | complete
review: pending              # pending | approved
phases: 2
steps: 6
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

### P-1: <phase goal, short>

| Step | Instruction | Files | Serves |
|------|-------------|-------|--------|
| S-1 | Add the test `retriesFailedOrder` to `OrderConsumerTest`. | `src/test/kotlin/.../OrderConsumerTest.kt` | T-1 |
| S-2 | Add the property `maxRetries` to `OrderConsumerConfig`. Set the default value to 3. | `src/main/kotlin/.../OrderConsumerConfig.kt` | AC-1, C-1 |

**Verify:** Run `./gradlew test --tests "*OrderConsumerTest"`.
**Expected result:** All tests pass.

### P-2: <phase goal, short>

<CAUTION lines go directly before the step they apply to.>

| Step | Instruction | Files | Serves |
|------|-------------|-------|--------|
| S-3 | ... | ... | ... |

**Verify:** ...
**Expected result:** ...

## Traceability

| AC   | Steps | Tests |
|------|-------|-------|
| AC-1 | S-1, S-2 | T-1 |

## Do not change

| Item | Reason |
|------|--------|
| `OrderEvent` schema | C-1: the schema must stay backward compatible. |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial plan |
