# Pear (Agentic)SDLC 

An agentic software development lifecycle (ASDLC), curated by André Pereira.

This repo is a set of [Agent Skills](https://agentskills.io/specification) that take a task from
its definition to an open pull request. Each phase is a skill with a clear input, a written
output, fail-fast checks and gates. Humans stay in control of the decisions that matter: the
plan and the pull request.

> **Status: 1.0.** Skills and templates only. Each phase runs by hand, and feedback goes through
> the chat with the agent. `pear`, the command-line tool that will run the phases, is in
> development in [`cli/`](cli/). It can show the status of a task with `pear status <task-id>`,
> and run the phases with pi with `pear run`. See [Roadmap](#roadmap).

## Why

Coding agents write code fast. The hard part is trusting what they produce. This pipeline
splits the work into small phases, makes each phase write its result to a file, and gates
progress on evidence: commands that ran and their exit codes, tests that failed first and then
passed, and human approval where judgment is needed.

## The pipeline

```
Task (human) → ingest → research → plan → implement → verify → human review → pr
                                    ▲                    (skippable)
                              human approval
```

| Phase | Skill | Reads | Writes | Gate |
|-------|-------|-------|--------|------|
| Task definition | (human) | | A task in a tracker or a spec file | |
| Ingest | `pear-ingest` | The task, linked docs | `ingest.md`: ACs (verbatim), scope, gaps, questions | Blocks on open blocking questions |
| Research | `pear-research` | `ingest.md`, the codebase, ADRs | `research.md`: where the change lands, patterns, tests, constraints | Blocks on new blocking questions |
| Plan | `pear-plan` | `ingest.md`, `research.md` | `plan.md`: test-first steps, in ASD-STE100 | **Human approval** |
| Implement | `pear-implement` | Approved `plan.md` | Code on one branch, one commit per phase, `implement.md` | Formatter, linter, tests |
| Verify | `pear-verify` | All artifacts, the diff | `verify.md`: GO or NO_GO with evidence | Independent agent, can be skipped by the user |
| Human review | (human) | The branch, `verify.md` | Go-ahead in chat | **Human** |
| PR | `pear-pr` | All artifacts, AGENTS.md | The pull request, `pr.md` | **Human approval** of title and description |

All artifacts for a task live in `.agents/work/<task-id>/` in your project. They are local
working files and are not committed.

## Repository layout

```
pear-asdlc/
├── skills/
│   ├── pear-ingest/      SKILL.md, assets/ingest.md
│   ├── pear-research/    SKILL.md, assets/research.md
│   ├── pear-plan/        SKILL.md, assets/plan.md, references/ste100.md
│   ├── pear-implement/   SKILL.md, assets/implement.md
│   ├── pear-verify/      SKILL.md, assets/verify.md
│   └── pear-pr/          SKILL.md, assets/pr.md, assets/pr-body.md
├── templates/
│   └── AGENTS.template.md
└── cli/                  pear, the orchestrator, in Go (in development)
```

Every skill follows the [Agent Skills](https://agentskills.io/specification) format:

- `SKILL.md`: the instructions, in the same order for every skill: Input, Output, Pre Flight
  (fail-fast checks), Steps, Fail Loud (where the skill changes things), Rules.
- `assets/`: the template of the artifact the skill writes. The agent fills the template.
  It never writes the artifact from memory.
- `references/`: extra material loaded only when needed.

## Install

### Use the skills

With the [`skills` CLI](https://github.com/vercel-labs/skills), install them globally for
your agent:

```bash
npx skills add pereira-a/pear-asdlc -g -a <agent>
```

`<agent>` is your coding agent, for example `claude-code` or `opencode`. Run
`npx skills add --help` for the full list.

This installs the latest state of `main`.

### Install a specific version

Each version is a git tag (see [Versions](#versions)). Pin the tag to get exactly that version.
Both forms work:

```bash
# shorthand with the tag after "#" (quote it: some shells treat "#" as a comment)
npx skills add "pereira-a/pear-asdlc#v1.0.0" -g -a <agent>

# GitHub URL with the tag in the path
npx skills add https://github.com/pereira-a/pear-asdlc/tree/v1.0.0 -g -a <agent>
```

### Work on the skills

To change the skills and use your edits at once, clone the repo and link each skill into your
agent's skills folder instead of installing a copy:

```bash
git clone https://github.com/pereira-a/pear-asdlc.git
# optional: check out a version instead of main
# git -C pear-asdlc checkout v1.0.0
ln -s "$PWD/pear-asdlc/skills/pear-ingest" ~/.claude/skills/pear-ingest
# repeat for each skill, and use your agent's skills folder
```

### Prepare a project

The skills describe the process. Your project's `AGENTS.md` gives them everything specific to
the project: commands, testing strategy, conventions, off-limits paths, git and PR rules,
tracker and git host.

1. Copy `templates/AGENTS.template.md` to `AGENTS.md` at the root of your project.
2. Fill in every section. A field left as a `<placeholder>` makes the skills stop and ask.
3. Add `.agents/work/` to your `.gitignore`.

## Use

In 1.0 you are the orchestrator. Run each phase yourself, read its artifact, and give feedback
in the chat.

1. **Ingest.** Ask your agent to run `pear-ingest` with a task ID and a spec file. If it
   blocks, answer the questions in the chat and run it again.
2. **Research.** Run `pear-research` for the task.
3. **Plan.** Run `pear-plan`. Read `plan.md`. Give feedback in the chat until you are happy,
   then approve the plan in `pear` at the plan gate, or set `review: approved` in `plan.md`
   by hand.
4. **Implement.** Run `pear-implement`. It works test-first, commits after each phase and runs
   the gate. If it stops, it says why and what it needs.
5. **Verify.** Start a **new session** and run `pear-verify`. The verifier must not see the
   conversation that produced the code. To skip verification, ask for it: the skip is recorded.
6. **Review** the branch yourself.
7. **PR.** Run `pear-pr` and confirm that you reviewed the change. `pear-pr` writes the text
   to `pr.md`, shows it, and waits for your yes before it pushes.

Some habits that help:

- Start a new session for each phase. If a phase only works with the previous chat in context,
  the artifacts are missing something.
- Re-running a phase updates its artifact: the version goes up and the changelog records your
  feedback.
- If you change an earlier artifact, run the later phases again. The skills check artifact
  versions and stop when they are out of sync.
- You can change the spec or the plan after the code exists. Run the phases again from the one
  that changed: the work continues on the same branch, and only the new steps run.

## The pear CLI

`pear` is the command-line tool that will run the phases in order and stop when a gate needs
you. It is in development: `pear run` runs the phases with [pi](https://pi.dev), `pear
feedback` sends feedback to one phase, `pear status` shows the state of a task and `pear show`
shows the result of one phase. The code is in [`cli/`](cli/).

Show the state of a task, the next action and the reason:

```bash
pear status <task-id>
```

Show the result of one phase of a task:

```bash
pear show <task-id> <phase>
pear show <task-id> <phase> --full
pear show <task-id> <phase> --open-artifact
```

`<phase>` is one of `ingest`, `research`, `plan`, `implement`, `verify` or `pr`. `pear show`
prints the title, the frontmatter fields and the sections that matter for that phase. The
`Result` group has the fields that matter for the phase. The `Details` group has the other
frontmatter fields in file order. `pear show` shows a warning with the reason when the phase is
out of date. It starts no agent and changes nothing on disk.

`--full` shows the complete artifact. It shows all fields, headings, text, code and table
cells. It does not show Markdown markers, YAML comments, code fence languages or the column
names of a table without rows. `--open-artifact` opens the artifact in your editor. `--full`
and `--open-artifact` cannot be used together. `pear show` does not compare the task spec with
`spec.md`. Only `pear run` does this check.

The editor is `nvim` when it exists in `PATH`. Otherwise `pear` uses `$VISUAL`, then
`$EDITOR`. `pear` divides the value of a variable at spaces. Quotes have no special meaning.
If the program does not exist, `pear` tries the next editor. If no editor is available, `pear`
tells you what to set.

`pear status` compares the file at the `source` field of `ingest.md` with `spec.md`. The
comparison ignores the frontmatter fields `status`, `dateModified` and `completedDate`. A
change to the body or to any other frontmatter field makes ingest out of date. When the spec
changed in content, `pear status` shows ingest as out of date and gives the same next action
as `pear run`. When `pear` cannot compare the spec, the last line has the form
`Spec:   not compared: <reason>`. A relative `file:` path starts at the project root.

Run the phases of a task. Each phase run starts a new pi session, and `pear` stops at each
gate:

```bash
pear run <task-id> <spec-link>
```

The command starts or continues a task. `--skip-verify` replaces the next run of verify with a skip.

When the spec changed in content, `pear run` says so before ingest starts and names the
phases that already have results. A change to `status`, `dateModified` or `completedDate`
does not make a phase out of date, so the run continues with the next phase.

While a headless phase runs, `pear run` shows a live area with the phase, the elapsed time,
the model and the last 10 lines of agent activity. The activity shows agent messages and
tool calls, marks a failed tool call, and announces provider retries and context compaction.
When the phase ends, the live area disappears and `pear` prints the result and its duration,
then the complete final message of the agent.

A failed phase prints the reason with a `✗ ` marker, the last activity lines and the path of
the phase log. It also prints the complete final message of the agent.

`pear` and agent text look different without color. `pear` uses `● ` for a running phase,
`✓ ` for a finished phase, `✗ ` for a failure and `▶ ` for what needs the user. Agent text
has the marker `  ┃ ` before each line. Other `pear` lines have a 2-space indent and no marker.

When standard output or standard error is not a terminal, `pear run` uses plain lines only.
It shows no live area, no color and no line that updates in place. The start, the result and
the final message are plain lines.

At each gate, `pear` reads the tables of the artifact as items and shows a view instead of
raw Markdown. What needs you comes first, and what helps you decide comes after it. Each item
shows its ID, such as `Q-1` or `DR-3`. Empty sections and rows with `none` are not shown. If
`pear` cannot read a section, it shows the problem and the original text of that section. If a
count in the frontmatter does not match the items, `pear` shows a warning with the file and
the field. The choices are the last lines, and `pear` reads a number from standard input. `o`
opens the artifact of the gate in your editor and shows the gate again when the editor closes.
If the editor fails, `pear` prints the error and shows the gate again. `q` stops `pear`. The
exit code is 0 only when the task is done: quitting at a gate gives exit code 1 and the text
`stopped: the task waits for you`.

At a feedback prompt, Enter sends, Shift+Enter adds a line and Ctrl+D cancels. `pear` shows
these keys while you write. The arrow keys, Home and End move the cursor. Ctrl+C stops `pear`.
Some terminals send the same key for Shift+Enter and Enter. Use Ctrl+J there. In tmux,
Shift+Enter needs `set -g extended-keys on`. When the input or the output is not a terminal,
a line end sends the text. When the last pi session of the phase does not exist, `pear` starts
a new session and says so. After a failure at a gate, you can send the
same text again. Only you approve a plan: after feedback, if the agent sets `review: approved`
in `plan.md`, `pear` sets the review back to pending and tells you. `pear` does not check who
approved a new plan: a fresh `plan` run that writes `review: approved` goes to the next phase.

In a terminal, titles that need you are bold, underlined and yellow. Other titles are bold and
cyan. Item IDs are bold, field labels are faint, and warnings are bold and yellow. In plain
mode, `pear` shows no styles. When `NO_COLOR` is set and not empty, `pear` shows no colors.
Bold, underlined and faint text stay. For an open decision, `pear` puts the label `Proposal` or
`Reason` on its own line, with the text below it. Other fields stay on one line with their
label.

The final review gate has the choice to open the pull request. When you choose it, `pear`
runs `pear-pr` headless to prepare the pull request in `pr.md`. It pushes nothing and opens
nothing. The next gate shows the title, the complete description, the branches and the state.
At that gate you can approve, give feedback or quit. A change to the text, the branches or the
commit makes the approval invalid and asks you again.

Only you approve a pull request. `pear` writes the approval in `pr.md`. If the agent writes
an approval or a result without your approval, `pear` removes it and tells you. After you
approve, `pear` starts a second headless `pear-pr` run. That run pushes the branch, opens the
pull request with the approved text and records the result in `pr.md`. When the pull request
is open, `pear` shows its URL and the run ends with exit code 0. When the push or the pull
request fails, `pear` shows the reason and the choice to try again. The approval stays on
disk, so the next `pear run` tries again.

In `pear status`, a prepared pull request that waits for your approval has the state
`needs review`. An approved pull request that is not open has the state `approved`. A failed
pull request has the state `failed`. An open pull request has the state `done`. A task that
finished before this change and has `status: complete` with `pr_url` in `pr.md` still has the
state `done`.
Send feedback to one phase of a task:

```bash
pear feedback <task-id> <phase>
pear feedback <task-id> <phase> --text "<feedback>"
```

`<phase>` is `ingest`, `research`, `plan`, `implement` or `verify`, and its artifact must
exist. Without `--text`, `pear` asks for the text. The feedback continues the last pi session
of the phase. After the answer, `pear` shows the same text as `pear status` and stops. It runs
no other phase. Feedback to the plan never approves it. Feedback to verify is for its
findings, for example to accept one. New code needs a new verification. The exit code is 0
when the agent finished. It is 1 for a failed session, for empty text and for a cancelled
input.

Put an optional `pear.yaml` in your project root to choose the harness and the model of each
phase. A missing key keeps its default:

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

You need:

- [Go](https://go.dev/doc/install), the version in [`cli/go.mod`](cli/go.mod) or later
- [golangci-lint](https://golangci-lint.run/) v2, only to change the code

There are no released binaries yet, so build it from source:

```bash
git clone -b main-cli https://github.com/pereira-a/pear-asdlc.git
cd pear-asdlc/cli
```

Run these commands in `cli/`:

| Purpose | Command |
|---------|---------|
| Run without a build | `go run ./cmd/pear` |
| Build a binary in `cli/bin/` | `go build -o bin/ ./cmd/pear` |
| Install to your Go bin folder | `go install ./cmd/pear` |
| Test | `go test ./...` |
| Format | `golangci-lint fmt ./...` |
| Lint | `golangci-lint run ./...` |

After a build, run `./bin/pear --help`. After an install, run `pear --help`. For that, the Go
bin folder must be in your `PATH`: it is `$(go env GOPATH)/bin`, unless you set `GOBIN`.

The rules for the code are in [`cli/AGENTS.md`](cli/AGENTS.md).

## Core principles

These are the principles I try to follow in this framework.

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

The skills apply them in a few concrete ways:

- **Fail fast:** every skill checks its inputs before doing any work, and stops with a clear
  message when something is missing.
- **Fail loud:** when something goes wrong mid-way, the skill stops and says so. It never
  improvises around a failure.
- **Evidence over claims:** every result has a command and an exit code. The verifier re-runs
  the gate itself.
- **Humans decide:** the plan and the pull request need a human yes. The skills never approve
  their own work, and `pear` removes an approval that a feedback run wrote. `pear` does not
  check who approved a new plan.
- **Unambiguous plans:** plans follow the ASD-STE100 Simplified Technical English writing rules,
  so each step has one meaning.

## Versions

This table tracks the major versions, and the minor versions worth noting.

| Version | Milestone | What it is |
|---------|-----------|------------|
| 1.0.0 | Artifacts only | The six `pear-*` skills, their artifact templates and the AGENTS.md template. Each phase runs by hand. Feedback and approvals go through the chat with the agent. |

## Roadmap

1.0 is the base. These are the ideas I plan to work on next.

- **Test the skills.** A small set of test tasks with known outcomes, run after every change to
  a skill.
- **Feedback format.** One format for review feedback, anchored to the pipeline IDs (AC-1, S-3,
  DR-1), so any review tool can feed the skills.
- **Review tools.** Use existing tools for review: [Plannotator](https://github.com/backnotprop/plannotator)
  for plans and [Hunk](https://github.com/modem-dev/hunk) for implementation diffs.
- **Orchestrator.** `pear`, in development in `cli/`. Runs the phases in order, enforces the gates, launches the review tools at
  the human gates and routes feedback to the right phase.
- **Ledger.** An append-only `events.jsonl` per task, written by the orchestrator and not by the
  model: phases, gate results with exit codes, approvals, retries, cost.
- **React to the PR.** A separate skill that triages review comments and failing CI checks and
  routes each one to the right phase. Replies stay drafts until I approve them.
- **Harness glue.** Thin extensions, for example for [pi](https://pi.dev), to launch reviews and
  block risky commands. The logic stays in the skills.
- **Dashboard.** A read-only view over the ledgers, once there are enough tasks to compare.

## Contributing

This is a personal, curated pipeline. Issues and ideas are welcome. I may not accept changes
that do not fit how I work.
