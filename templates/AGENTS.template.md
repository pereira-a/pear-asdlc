# AGENTS.md

> **How to use this template**
>
> Copy this file to `AGENTS.md` at the root of your project and fill in every section.
> The `pear-*` skills describe the process. This file gives them everything specific
> to your project.
>
> - Text in `<...>` is a placeholder. A placeholder counts as **not filled**. A skill
>   that needs a value and finds a placeholder stops and asks. It never guesses.
>   Patterns inside backticks, like `feature/<task-id>`, are real values and stay.
> - If something does not apply, write `none` or `not configured`. Do not leave it
>   blank: a blank looks the same as a section you forgot.
> - Write rules as short, single-line statements. Agents can cite them, and
>   `pear-verify` can check them. "Keep the code clean" cannot be checked.
> - For tools that read `CLAUDE.md`, add a symlink: `ln -s AGENTS.md CLAUDE.md`.
>
> Delete this box when you are done.

## Project overview

<2-4 sentences: what this project does, who uses it, and what it talks to.>

**Components:**

- `<path>`: <what it is, for example "order-service, Spring Boot app">
- `<path>`: <...>

## Environment

- **Runtime:** <for example "JDK 21, Kotlin 2.1">
- **Required services for tests:** <for example "Docker (Testcontainers)", or none>
- **Environment variables:** <names only, never values, for example `KAFKA_BOOTSTRAP_SERVERS`>, or none
- **Setup:** <one command, for example `./gradlew build -x test`>, or none

## Commands

| Purpose | Command |
|---------|---------|
| Install / build | `<./gradlew build -x test>` |
| Format (write) | `<./gradlew ktlintFormat>` or `not configured` |
| Format (check only) | `<./gradlew ktlintCheck>` or `not configured` |
| Lint | `<./gradlew detekt>` or `not configured` |
| All tests | `<./gradlew test>` |
| One test class | `<./gradlew test --tests "*ClassName">` |
| Integration tests | `<./gradlew integrationTest>` or `not configured` |
| Run locally | `<./gradlew bootRun>` or `not configured` |

**Gate:** `pear-implement` runs format (write), lint and all tests. `pear-verify` runs
format (check only), lint and all tests. Every gate command must exit 0.
The test command is required. A pipeline run cannot start without it.

## Testing strategy

- **Pyramid:** <for example "mostly unit tests, integration tests for Kafka and
  database boundaries, no end-to-end tests in this repo">
- **Unit tests:** <framework>, in <location>, named <rule, for example
  `src/test/kotlin/<same package>/<ClassName>Test.kt`>
- **Integration tests:** <framework>, in <location>, named <rule>, or none
- **Test data:** <fixtures, builders or factories to reuse>, or none
- **Not unit-tested on purpose:** <for example "generated code, configuration
  classes">, or none
- **Rules:**
  - <for example "One behavior per test. Test names describe the behavior.">
  - <for example "No mocks for classes we own. Use fakes.">

## Code conventions

One rule per line. Add or remove lines as needed.

- <for example "Kotlin: no `!!`. Use safe calls or explicit checks.">
- <for example "Public functions have explicit return types.">
- <for example "Constructor injection only. No field injection.">
- <for example "Log with structured fields. No string concatenation in log calls.">
- <for example "Errors cross module boundaries as sealed result types, not exceptions.">

## Architecture

- **ADRs:** <location, for example `docs/adr/`>, or not configured
- **Key boundaries:** <for example "domain never imports infrastructure">, or none
- **Contracts that must stay compatible:** <for example "Avro schemas in
  `schemas/`, public REST API in `openapi.yaml`">, or none

## Off-limits paths

- `<path>`: <reason, for example "generated from openapi.yaml">
- `<path>`: <reason, for example "vendored library">

## Security

- Never commit secrets, tokens or credentials. Secrets live in <location, for
  example "the environment / a vault">.
- <for example "Never log personal data (names, emails, addresses).">
- <for example "New dependencies need a note in the PR description.">

## Git

- **Base branch:** <main>
- **Branch name:** <`feature/<task-id>`> (default if not set: `feature/<task-id>`)
- **Commit format:** <Conventional Commits: `<type>(<scope>): <summary>`>
- **Commit limits:** <subject 72 characters or fewer, imperative mood>
- **Pipeline commits:** one commit for each plan phase: `<task-id>: P-n <phase goal>`
- Agents never force-push, rewrite history or push to the base branch.

## Pull requests

- **Title format:** <`<type>: <summary> (<task-id>)`>
- **Description:** <the repo template at `.github/pull_request_template.md`, or
  these sections: Summary, Changes, Acceptance criteria, How to verify, Notes for reviewers>
- **Task link format:** <for example `Closes PROJ-123` or `Closes #123`>
- **Labels:** <for example "one of feature, bugfix, chore">, or none
- **Reviewers:** <users or teams>, or none
- **Open as:** <draft | ready> (default: draft)
- **Merge strategy:** <squash | merge | rebase> (for reference only, agents never merge)

## Tooling

| Role | Configured? | Tool and access |
|------|-------------|-----------------|
| Issue tracker | <yes/no> | <for example "GitHub Issues via `gh`", "Jira via the Atlassian MCP"> |
| Task ID format | <yes/no> | <for example `#123`, `PROJ-123`> |
| Git host | <yes/no> | <for example "GitHub via `gh`"> |
| Docs / wiki | <yes/no> | <for example "Confluence via the Atlassian MCP"> |

## Agent working files

- `.agents/work/` holds local working files for the `pear-*` pipeline, one folder
  per task: `.agents/work/<task-id>/`. Keep `.agents/work/` in `.gitignore`.
- Edit or delete files in `.agents/work/` only inside the folder of the task you are
  working on. Never touch the folders of other tasks.
