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

- Use what `go.mod` already lists first. If own code for a general problem (parsing, terminal,
  layout) would pass about 100 lines, the plan compares it with a maintained library.
- Search for an existing helper before you write one. The third copy becomes a function.
- Use the language and the standard library of the Go version in `go.mod` before you write a loop
  or a helper: `slices`, `maps`, `cmp.Or`, `min` and `max`, `strings.Cut`, `errors.Join`,
  `errors.AsType`, and `regexp` for a fixed text format. Look with `go doc slices`.
  - Do not write a function that only wraps one such call and has one caller.
  - Keep the plain loop when the standard function is harder to read, such as a double negation.
- A function stays under a cognitive complexity of 20. The linter checks this.
- Use Cobra for commands. Commands parse input, call the logic and print. They hold no rules.
- Return errors. Do not use `panic`, and call `os.Exit` only in `main`.
- Add context to errors: `fmt.Errorf("read %s: %w", path, err)`.
- An error about an artifact names the file and the field.
- An unknown value in an artifact is an error. Never guess and never use a silent default.
- No mutable package-level variables. A package variable that is never changed is fine, such as
  a compiled regular expression or a table.
- Pass `context.Context` as the first parameter to functions that start a process.
- Define an interface where it is used, and only when there are two implementations or a test
  needs one.
- Results go to stdout. Errors and progress go to stderr.
- Exported names have a doc comment. Other names need one only when it adds something. Explain
  why where the code would surprise a reader.

## Architecture

- **ADRs:** see `../AGENTS.md`
- **Key boundaries:**
  - The logic that decides the next action is pure: no files, git, processes or clock. It gets
    the state as input and returns an action.
  - The state comes only from disk. `pear` has no database and no hidden state.
    `run.json` records the last session of a task and never decides the next action.
  - `pear` writes the plan approval and the pull request approval. It also removes an approval
    or a result that an agent wrote without the user. The skills write the rest.
  - Code for one harness, such as pi, stays in its own package.
  - `internal/app` and `internal/run` work without a terminal. They return data and errors, and
    report progress through `run.Progress`. They never print, never ask and never import a screen
    package. The linter checks the imports. `internal/command` has the conversation with the user.
- **Scope:** build for this pipeline. Do not add options, plugins or abstractions for other
  pipelines until a task asks for them.
- **Contracts that must stay compatible:** the artifact frontmatter in `../skills/*/assets/`,
  and sections, see `../AGENTS.md`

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
