# AGENTS.md

This file has the rules for the whole repo. `cli/AGENTS.md` adds the rules for the Go code.
Both apply to work in `cli/`. If they disagree, `cli/AGENTS.md` wins there.

## Project overview

pear-asdlc is an agentic software development lifecycle. It takes a task from its definition
to a pull request, in phases with written artifacts and gates. This repo has the skills for
each phase, and `pear`, the command-line tool that will run them. It is a public, personal
project.

**Components:**

- `skills/`: the `pear-*` Agent Skills, one folder per phase, Markdown only
- `templates/`: files that users copy to their own projects
- `cli/`: `pear`, the orchestrator, written in Go. Read `cli/AGENTS.md` before you work there

## Environment

- **Runtime:** none for the skills and templates. For Go, see `cli/AGENTS.md`
- **Required services for tests:** none
- **Environment variables:** none
- **Setup:** none
- **Where to start a session:** in `cli/` for Go work, in the repo root for everything else.
  A session in the root does not load `cli/AGENTS.md` by itself.

## Commands

The skills and templates have no build and no automated tests. For a change in `cli/`, use the
commands in `cli/AGENTS.md`.

| Purpose | Command |
|---------|---------|
| Install / build | `not configured` |
| Format (write) | `not configured` |
| Format (check only) | `not configured` |
| Lint | `not configured` |
| All tests | `not configured` |
| One test class | `not configured` |
| Integration tests | `not configured` |
| Run locally | `not configured` |

**Gate:** for tasks in `cli/`, the gate in `cli/AGENTS.md`. A task that changes only skills or
templates has no test command, so `pear-implement` cannot run it. Make those changes by hand.

## Testing strategy

- **Skills:** tested by hand, by running the pipeline on a real task
- **Go code:** see `cli/AGENTS.md`

## Code conventions

Skills:

- Section order in every `SKILL.md`: Input, Output, Pre Flight, Steps, Fail Loud (only where
  the skill changes things), Rules.
- Write rules that can be checked. "Keep it clean" cannot be checked.
- A skill works by hand, without `pear`.
- A skill does not depend on one model or one harness.
- Each artifact has a template in the `assets/` folder of the skill that writes it.
- If a skill reads a section or a field, the skill of an earlier phase writes it.

Documentation:

- Plain, short sentences. No em dashes.
- Update `README.md` in the same change when the behavior it describes changes.

## Architecture

- **ADRs:** `docs/adr/`, in MADR 4.0 format. None yet
- **Key boundaries:** skills hold the reasoning. `pear` holds the order, the state and the
  gates. `pear` never needs a skill to decide what comes next
- **Contracts that must stay compatible:** the frontmatter of the artifacts, and the sections
  and columns in the table below. Both are defined in `skills/*/assets/`. `pear` reads them.
  A change to a field, a section heading, a column or a value changes the skills and `cli/`
  together

`pear` ignores extra columns, and extra text or tables in a section. These rules also apply:

- A value can have a remark after it, for example `no, resolved` or `note (was blocker)`.
- A question with the remark `resolved` in `Blocking` is not open.
- A decision is made when its ID ends with `(decided)` or its proposal starts with `Decided:`.
  `decisions_for_review` counts only the other decisions.
- A section without items has the text `None.` or a row with `none`.
- A phase in `plan.md` has the heading `### P-<number>: <goal>` or `### P-<number> (v<n>): <goal>`.
- A `|` in a cell is in a code span or has a backslash before it.

| Section | File | Columns | Values |
|---------|------|---------|--------|
| `Dependencies and blockers` | `ingest.md` | `ID`, `Depends on`, `Status`, `Blocking` | `Blocking`: `yes`, `no` |
| `Open questions` | `ingest.md`, `research.md` | `ID`, `Question`, `Blocking`, `Who can answer` | `Blocking`: `yes`, `no` |
| `Assumptions` | `ingest.md` | `ID`, `Assumption`, `Risk if wrong` | free text |
| `Assumptions check` | `research.md` | `Ingest ID`, `Status`, `Evidence` | `Status`: `confirmed`, `contradicted`, `unverified` |
| `Decisions for review` | `plan.md` | `ID`, `Decision`, `Proposal`, `Reason` | free text |
| `Phases and steps` | `plan.md` | `Step`, `Instruction` | free text |
| `Not planned` | `plan.md` | `Item`, `Reason` | free text |
| `Phase verification` | `implement.md` | `Phase`, `Command`, `Result` | free text |
| `Gate` | `implement.md` | `Check`, `Command`, `Exit code`, `Result` | free text |
| `Deviations` | `implement.md` | `ID`, `Step`, `What happened`, `Needed` | free text |
| `Acceptance criteria` | `verify.md` | `AC`, `Verdict`, `Notes` | `Verdict`: `met`, `partial`, `not met`, `gone`, `not gone` |
| `Findings` | `verify.md` | `ID`, `Severity`, `Finding`, `Evidence`, `Returns to` | `Severity`: `blocker`, `note` |
| `Needs attention` | `pr.md` | `ID`, `Item`, `Needed` | free text |

## Off-limits paths

- `CHANGELOG.md` and `cli/CHANGELOG.md`: generated by release-please
- `version.txt` and `.release-please-manifest.json`: generated by release-please

## Security

- Never commit secrets, tokens or credentials.
- This repo is public. Never commit private notes, personal paths, or names of employers and
  clients.

## Git

- **Base branch:** `main-cli` for work in `cli/`, `main` for everything else. Create the branch
  from its base branch, and open the PR against it. Only the user merges `main-cli` into `main`
- **Branch name:** [Conventional Branch](https://conventional-branch.github.io/):
  `<type>/<description>`, lowercase words with hyphens. Types: `feat`, `fix`, `chore`.
  For a pipeline task, the description is the task ID: `feat/<task-id>`
- **Commit format:** [Conventional Commits](https://www.conventionalcommits.org/):
  `<type>(<scope>): <summary>`
  - Types: `feat`, `fix`, `docs`, `refactor`, `test`, `build`, `ci`, `chore`
  - Scopes: `cli`, `skills`, `templates`, or one skill without its prefix, such as `plan`.
    Leave the scope out when none fits
  - A breaking change has `!` before the colon and a `BREAKING CHANGE:` footer
- **Commit limits:** subject of 72 characters or fewer, imperative mood, no period at the end
- **Pipeline commits:** one commit for each plan phase, in the commit format above. Put the
  task ID in the body, not in the subject
- **Releases:** release-please reads the commits on `main`. `feat` makes a minor release and
  `fix` makes a patch release, so use them only for changes that users notice
- **Versions:** `pear` has the tags `cli/v<version>`, and the rest of the repo has `v<version>`.
  The files that a commit changes decide which one it releases, not its scope. A commit that
  changes files in `cli/` and outside it releases both
- Agents never force-push, rewrite history or push to `main` or `main-cli`.

## Pull requests

- **Title format:** same as the commit format, because a squash merge uses it as the commit
- **Description:** these sections: Summary, Changes, Acceptance criteria, How to verify, Notes
  for reviewers
- **Task link format:** none. Write the task ID in the Summary
- **Labels:** none
- **Reviewers:** none
- **Open as:** draft
- **Merge strategy:** merge, or squash when the history is messy (for reference only, agents
  never merge)

## Tooling

| Role | Configured? | Tool and access |
|------|-------------|-----------------|
| Issue tracker | no | Tasks are spec files that the user gives to `pear-ingest` |
| Task ID format | yes | Lowercase words with hyphens, such as `pear-core-and-status` |
| Git host | yes | GitHub via `gh` |
| Docs / wiki | no | none |

## Agent working files

- The project root is the folder that has `.git`. `cli/` is not a project root, even though it
  has an `AGENTS.md`.
- `.agents/work/` in the project root holds local working files for the `pear-*` pipeline, one
  folder per task: `.agents/work/<task-id>/`. It is in `.gitignore`. Never create
  `cli/.agents/`.
- Edit or delete files in `.agents/work/` only inside the folder of the task you are
  working on. Never touch the folders of other tasks.
