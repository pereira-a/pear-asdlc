---
task_id: finished-task
phase: research
version: 1
based_on_ingest_version: 1
status: complete             # draft | complete
gate: pass                   # pass | block
blocking_questions: 0
contradicted_assumptions: 0
created_at: 2026-12-19T10:00:00Z
model: claude-sonnet-5-5
---

# Research: <task title>

## Summary

<2-3 sentences: where the change lands in the codebase and the most
important constraint. No solution.>

## Project guidance

| Source | Relevant points |
|--------|-----------------|
| AGENTS.md | ... |
| docs/adr/0007-event-versioning.md | ... |

## Acceptance criteria map

<One row per AC from ingest, also the removed ones. Describe today's
behavior, not the change.>

| AC   | Components and files | Behavior today | Notes |
|------|----------------------|----------------|-------|
| AC-1 | `order-service`: `src/main/kotlin/.../OrderConsumer.kt:42` | ... | |
| AC-2 | none yet, similar code in `...` | not implemented | new feature |
| AC-3 (removed) | `src/main/kotlin/.../OrderExport.kt`, `OrderExportTest.kt` | implemented by this task | no active AC needs this code |

## Relevant code

| Path | Role | Why it matters |
|------|------|----------------|
| `src/main/kotlin/.../OrderConsumer.kt` | Kafka consumer for orders | entry point for AC-1 |

## Patterns to follow

| Pattern | Example | Applies to |
|---------|---------|------------|
| Retry with backoff | `src/main/kotlin/.../PaymentClient.kt:88` | AC-1 |

## Tests

- **Framework:** <e.g. JUnit 5 + Testcontainers>
- **Location:** <e.g. `src/test/kotlin/...`>
- **Run:** `<exact command>`
- **Not covered today:** <touched areas with no tests, or "none">

## Constraints

<Every constraint needs a source. No source = write it as a question.>

| ID  | Constraint | Source | Applies to |
|-----|------------|--------|------------|
| C-1 | Event schemas must stay backward compatible | `docs/adr/0007-event-versioning.md` | AC-1 |

## Assumptions check

<One row per assumption from ingest.>

| Ingest ID | Status | Evidence |
|-----------|--------|----------|
| A-1 | confirmed / contradicted / unverified | `path:line` or "not found" |

## Risks

| ID  | Risk | Evidence | Impact |
|-----|------|----------|--------|
| R-1 | ... | `path:line` | low / medium / high |

## Open questions

| ID   | Question | Blocking | Who can answer |
|------|----------|----------|----------------|
| RQ-1 | ... | yes / no | ... |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial research |
