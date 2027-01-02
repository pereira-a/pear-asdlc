# pear

`pear` is an orchestrator for coding agents. It takes a task from its spec to an open pull
request, one phase at a time, and stops when a decision is yours.

This repo has two parts:

- **The skills:** six `pear-*` [Agent Skills](https://agentskills.io/specification), one for
  each phase. They tell the agent how to do the work.
- **`pear`:** a command-line tool that runs the skills in order, checks their results and asks
  you at the gates.

## Why

Coding agents write code fast. The hard part is trusting what they produce. `pear` splits the
work into small phases. Each phase writes its result to a file, and the next phase starts only
when the checks pass or you approve.

## How it works

```
spec → ingest → research → plan → implement → verify → pr
                             ▲                    ▲     ▲
                        you approve        you review  you approve
```

| Phase | What it does | What stops it |
|-------|--------------|---------------|
| `ingest` | Reads the spec: acceptance criteria, scope, gaps | Open questions that block the work |
| `research` | Finds where the change goes in the code | New questions that block the work |
| `plan` | Writes small, test-first steps | **Your approval** |
| `implement` | Writes the code on a branch, one commit for each phase of the plan | Formatter, linter and tests |
| `verify` | Checks the work in a new session: `GO` or `NO_GO` | Problems it finds, then **your review** |
| `pr` | Prepares the title and description, then opens the pull request | **Your approval** |

Each phase runs in its own agent session. The results are Markdown files in
`.agents/work/<task-id>/` in your project. They hold the full state of the task, so you can stop
`pear` and continue later.

## Install

You need:

- [Go](https://go.dev/doc/install), the version in [`cli/go.mod`](cli/go.mod) or later
- [pi](https://pi.dev), with access to the models that you want to use
- Node.js, only to install the skills with `npx`
- The command-line tool of your git host, such as `gh`, to open pull requests

`pear` is tested on Linux. It builds for macOS, but it is not tested there.

```bash
go install github.com/pereira-a/pear-asdlc/cli/cmd/pear@latest
npx skills add pereira-a/pear-asdlc -g -a pi
```

`go install` puts `pear` in `$(go env GOPATH)/bin`. This folder must be in your `PATH`.

## Prepare your project

1. Copy [`templates/AGENTS.template.md`](templates/AGENTS.template.md) to `AGENTS.md` in the
   root of your project, and fill in every section. The skills read your commands, conventions
   and git rules from it. They stop when they find a `<placeholder>`.
2. Add `.agents/work/` to your `.gitignore`.
3. Optional: add a `pear.yaml` to choose the model for each phase. These are the defaults:

```yaml
harness: pi
models:
  ingest: deepseek/deepseek-flash
  research: deepseek/deepseek-flash
  plan: anthropic/claude-opus-5-6
  implement: deepseek/deepseek-flash
  verify: anthropic/claude-opus-5-6
  pr: deepseek/deepseek-flash
```

Add a `worktree` section to leave out folders from the copy into each task worktree, and to
run one setup command after the copy:

```yaml
worktree:
  exclude: [data/, .cache]
  setup: uv sync
```

`exclude` has paths from the project root without patterns. `setup` is split at spaces. Single
and double quotes keep words together, and there are no variables, pipes or `&&`. For more, name
a script.

## Use

Write the task in a Markdown file, choose a task ID, and run `pear` in your project:

```bash
pear run add-order-retry specs/add-order-retry.md
```

`pear` runs the phases and stops at each gate. There it shows what needs you, and you choose:
approve, give feedback, open the file in your editor, or quit. Run the same command again to
continue.

| Command | What it does |
|---------|--------------|
| `pear` | Opens the list of tasks. Open a task to see its state, its changes, its phases and its spec |
| `pear run <task-id> <spec>` | Starts or continues a task |
| `pear status <task-id>` | Shows the state of each phase and what comes next |
| `pear show <task-id> <phase>` | Shows the result of one phase. `--full` shows all of it |
| `pear feedback <task-id> <phase>` | Sends feedback to one phase, except `pr` |

Run `pear <command> --help` for all options.

### The TUI

`pear` without a command opens the task list. Open a task to see its state, its phases, its
changes and its spec. Press `1` to `6` to read a phase. `enter` opens and closes a row, `z`
opens or closes all, `/` searches the phase, and `g` lists the IDs that the cursor row names.
`o` opens the artifact in your editor. `esc` goes back. `?` shows all keys.

Good to know:

- When you change the spec, `pear run` starts again from `ingest`. The work continues on the
  same branch.
- `pear` opens files in `nvim`, or in `$VISUAL` or `$EDITOR` when `nvim` is not installed.
- After feedback, `pear` removes an approval that the agent wrote. It does not check who
  approved a new plan.
- The event log of each session is in `.agents/work/<task-id>/logs/`. Each session also has a small
  JSON file next to its log with why it started, how it ended, its commits and fingerprints of
  the artifacts. While a tool runs, its latest output is in `<phase>-<time>.live.json`, which is
  removed when the tool ends. The event log keeps the final output of a tool once, not the
  repeated output of a running tool.
- While an agent works on a task, a second `pear run` or `pear feedback` for that
  task is refused with `M9 already runs: implement, since 09:12.` and exit code 1.
- While an agent works on a task, `pear status` shows `Runs:   implement, since 09:12`
  directly below `Task:`.
- Each task folder has `run.lock` and `run.json`. The operating system frees the
  lock when pear and its agent end, so a crash does not leave a task running.
  `run.json` records the last session, its result and its reason. It never decides
  the next action.

### Where the agents work

Each task runs in its own git worktree outside your checkout, at
`~/.local/share/pear/worktrees/<repo>/<task-id>/`. The repository folder name has a short hash
of the checkout path, so two repositories with the same name do not share a folder. The agents
edit code in the worktree. Your checkout keeps its branch and its files. The task files stay in
`.agents/work/<task-id>` in your checkout, and the worktree has a link to them at the same path.

Before the first agent starts, pear copies the files that git ignores in your checkout, such as
`node_modules` and `.env`. The copy shares disk space where the file system can. Pear leaves out
`.agents/work`, paths in `worktree.exclude`, and Python environments (a folder with `pyvenv.cfg`).
It never overwrites a path that exists in the worktree already: folders are merged and files are
skipped. When there is no `worktree.setup` and pear leaves out a Python environment, it says so
once. When `worktree.setup` fails, pear shows its message and starts no agent.

The task starts from the branch that is checked out in your checkout. If the project has no
commit yet, the agents work in your checkout and pear shows a notice. When the task already has a
branch, pear uses that branch for the worktree. If your checkout is on that branch, switch it to
another branch first. Pear says: `Your checkout is on feat/m9. Switch it to another branch, then
run pear run M9 <spec> again.`

Pear also finds your checkout when you start it inside one of its worktrees. In the overview,
`enter` or `→` opens the Worktree section, `←` closes it, and `o` opens the worktree folder in
your editor.

### Without pear

The skills also work by hand, with any agent that supports Agent Skills. Install them with your
agent's name after `-a`, and run them in the order above. Use a new session for each phase, and
set `review: approved` in `plan.md` when you accept the plan.

## Principles

1. **Gate progress with facts, not vibes.** The model never defines its own success. "Done"
   is something you can check mechanically, like a test in TDD: a command with an expected
   exit code, an artifact that must exist, an acceptance criterion with a test that proves it.
2. **Context needs precision, not volume.** Give an agent only the guides, files and paths the
   current task needs. Every phase reads the artifacts of the phases before it, not the whole
   history.
3. **Any model.** The skills work with any model: proprietary or open-weight, remote or local.
   The model is the non-deterministic part. Everything around it should be deterministic.
4. **Rules and contracts are different things.** Rules describe intent and constraints. They
   go through the model, and the human reviews how the model reads them. Contracts describe
   completion: tests, schemas, exit codes. They go through the runtime, not the model.
5**Humans in control.** The plan and the pull request need your approval.

## Versions

`pear` and the skills have separate versions:

| Part | Tags | Changes |
|------|------|---------|
| `pear` | `cli/v1.0.0` | [`cli/CHANGELOG.md`](cli/CHANGELOG.md) |
| Skills and templates | `v2.0.0` | [`CHANGELOG.md`](CHANGELOG.md) |

`pear` 1.1 needs version 2.1 of the skills or later. To install these versions:

```bash
go install github.com/pereira-a/pear-asdlc/cli/cmd/pear@v1.0.0
npx skills add "pereira-a/pear-asdlc#v2.0.0" -g -a pi
```

## Roadmap

- Review tools at the gates: [Plannotator](https://github.com/backnotprop/plannotator) for plans
  and [Hunk](https://github.com/modem-dev/hunk) for diffs
- Ledger
- PR comment and reviews reactive
- More pipelines (operational, pr-review, vulnerability remediation, etc)
- ...

## Development

The code is in `cli/`, and its rules are in [`cli/AGENTS.md`](cli/AGENTS.md). Run these commands
in `cli/`. The linter is [golangci-lint](https://golangci-lint.run/) v2.

```bash
go run ./cmd/pear
go test ./...
golangci-lint run ./...
```

This is a personal project. Issues and ideas are welcome, but I may not accept changes that do
not fit how I work.

## License

[Apache License 2.0](LICENSE).
