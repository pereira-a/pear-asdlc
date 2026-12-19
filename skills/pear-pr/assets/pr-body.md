<!-- Default PR description. Used only when AGENTS.md and the repo PR
template do not define one. Remove these comments in the final text. -->

## Summary

<!-- 2-4 short sentences: what changed and why, in the reviewer's terms. -->

Closes <task link or ID>.

## Changes

<!-- One bullet for each logical change. Usually one for each plan phase. -->

- ...

## Acceptance criteria

| Criterion | Proven by |
|-----------|-----------|
| <AC text, shortened if long> | `OrderConsumerTest.retriesFailedOrder` |

## How to verify

<!-- Exact steps. One instruction in each step. -->

1. Run `./gradlew test --tests "*OrderConsumerTest"`.
2. Make sure that all tests pass.

## Notes for reviewers

<!-- Deviations, verify notes, "Not planned" items, risks.
Write "None." if there is nothing. -->

- ...
