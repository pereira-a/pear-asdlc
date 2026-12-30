# AGENTS.md

Rules for `pear`, the Go code in this folder. The rules in `../AGENTS.md` also apply.

## Project overview

`pear` is a command-line tool that runs the `pear-*` skills in order. It reads the artifacts of
a task, decides what comes next, and stops when a gate needs the developer. It is
deterministic: no model takes part in its decisions.

**Components:**

- `cmd/pear/`: the entry point
- `internal/`: all other packages

## Environment

- **Runtime:** Go, the version in `go.mod`
- **Tools:** golangci-lint v2, for format and lint
- **Required services for tests:** none
- **Environment variables:** none
- **Setup:** `go mod download`

## Commands

Run every command in `cli/`.

| Purpose | Command |
|---------|---------|
| Install / build | `go build ./...` |
| Format (write) | `golangci-lint fmt ./...` |
| Format (check only) | `golangci-lint fmt --diff ./...` |
| Lint | `golangci-lint run ./...` |
| All tests | `go test ./...` |
| One test | `go test -run '^TestName$' ./internal/<package>` |
| Integration tests | `not configured` |
| Run locally | `go run ./cmd/pear` |

**Gate:** `pear-implement` runs format (write), lint and all tests. `pear-verify` runs
format (check only), lint and all tests. Every gate command must exit 0.

## Testing strategy

- **Pyramid:** mostly unit tests. A few tests run a whole command against a task folder
- **Unit tests:** the standard `testing` package with Testify, next to the code, named
  `<file>_test.go`
- **Integration tests:** none
- **Test data:** task folders in `testdata/`, with real artifact files
- **Not unit-tested on purpose:** `cmd/pear/main.go`
- **Rules:**
  - Use table-driven tests with `t.Run` when cases differ only in data.
  - From Testify, use only `require` and `assert`. No `mock` and no `suite`.
  - Use `require` when the test cannot continue after a failure. Use `assert` for the rest.
  - Test names describe the behavior.
  - Tests that write files use `t.TempDir()`.
  - Tests never call a model, the network or a real harness. Use a fake executable.
  - No mocks for packages we own.

## Code conventions

- Use the standard library first. A new dependency needs a reason in the plan.
- Use Cobra for commands. Commands parse input, call the logic and print. They hold no rules.
- Return errors. Do not use `panic`, and call `os.Exit` only in `main`.
- Add context to errors: `fmt.Errorf("read %s: %w", path, err)`.
- An error about an artifact names the file and the field.
- An unknown value in an artifact is an error. Never guess and never use a silent default.
- No mutable package-level variables.
- Pass `context.Context` as the first parameter to functions that start a process.
- Define an interface where it is used, and only when there are two implementations or a test
  needs one.
- Results go to stdout. Errors and progress go to stderr.
- With `--json`, stdout has only valid JSON.
- Exported names have a doc comment.

## Architecture

- **ADRs:** see `../AGENTS.md`
- **Key boundaries:**
  - The logic that decides the next action is pure: no files, git, processes or clock. It gets
    the state as input and returns an action.
  - The state comes only from disk. `pear` has no database and no hidden state.
  - `pear` writes the plan approval and the pull request approval. It also removes an approval
    or a result that an agent wrote without the user. The skills write the rest.
  - Code for one harness, such as pi, stays in its own package.
- **Scope:** build for this pipeline. Do not add options, plugins or abstractions for other
  pipelines until a task asks for them.
- **Contracts that must stay compatible:** the artifact frontmatter in `../skills/*/assets/`,
  and sections, see `../AGENTS.md`, and the `--json` output

## Off-limits paths

- `../skills/`, `../templates/`: change them only when the task says so

## Security

- Start processes with `exec.CommandContext` and separate arguments. Never build a shell string.
- Treat a task ID as untrusted input. Reject one that leaves `.agents/work/`.
- Never print environment variables or the full environment of a process.

## Git

Same as `../AGENTS.md`, with these values for this folder:

- **Base branch:** `main-cli`. Create task branches from it, never from `main`
- **Commit scope:** `cli`

## Pull requests

Same as `../AGENTS.md`. Open them against `main-cli`.

## Tooling

Same as `../AGENTS.md`.

## Agent working files

Same as `../AGENTS.md`. The work files are in `../.agents/work/`, never in `cli/`.
