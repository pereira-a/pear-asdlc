---
name: pear-pr
description: Final phase of the agentic SDLC pipeline. After verification and human review, prepares the pull request in .agents/work/{task-id}/pr.md, following the PR conventions in AGENTS.md or a default format. It pushes the branch and opens the PR only after the user approves, in the chat or in pear. Records the result in pr.md. Use when a verified task is ready for a pull request.
metadata:
  pear_asdlc_phase: "pr"
  previous_phase: "pear-verify"
---

# PR

Open one pull request that a reviewer can understand without reading the
pipeline artifacts. This phase creates the PR. It does not react to reviews.

## Input

- A task ID with `verify.md` in `.agents/work/<task-id>/`.
- The user's go-ahead in chat after their review, or an approval of
  `pr.md` in `pear`.

## Output

- `.agents/work/<task-id>/pr.md`, built from `assets/pr.md`. It prepares
  the pull request in `pr.md`. It pushes and opens it only after the user
  approves, in the chat or in `pear`.
- After the approval: the task branch pushed, and one pull request opened
  (draft by default).
- A short report: PR URL, title, draft or ready.

## Pre Flight

Run these checks in order before anything else. On the first failure,
stop, push nothing, and report:

    PRE-FLIGHT FAILED: <check>
    Reason: <what is missing or wrong>
    Needed: <what the user must provide or fix>

1. **Task ID given.** If not, list the folders in `.agents/work/` and ask.
2. **Project root found.** A parent folder with `AGENTS.md` or `.git`.
3. **Templates available.** `assets/pr.md` and `assets/pr-body.md` exist
   in this skill.
4. **Verification accepted.** `verify.md` has `verdict: GO`, or
   `verdict: SKIPPED` with `skipped_by: user`.
5. **Nothing changed since verification.** `based_on_implement_version`
   in `verify.md` equals the `version` in `implement.md`. For `GO`, the
   branch HEAD equals `verified_commit`, or the user reviewed the branch
   and wants no new verification.
6. **Human review done.** The user said in this chat, or the prompt
   says, that the user reviewed the change and wants the pull request.
7. **Branch ready.** The branch in `implement.md` is checked out and
   `git status` is clean. The check for an open pull request applies only
   when the skill prepares. The open run does the lookup in step 8.
8. **Git host reachable.** `AGENTS.md` names the git host and tool. If it
   does not, and the remote is on GitHub and `gh` is authenticated, use
   `gh`. Otherwise fail. Do not guess another tool.

## Steps

If the prompt says that the user approved `pr.md` in `pear`, make sure
that `pr.md` has `review: approved`. Then go to step 8.

1. **Load the inputs.** Read `ingest.md` (title, ACs, source),
   `plan.md` (approach, phases), `implement.md` (branch, commits,
   deviations), `verify.md` (verdict, notes) and `AGENTS.md`.

2. **Find the PR conventions.** Use the first source that exists:
   1. the PR section of `AGENTS.md` (title format, description sections,
      labels, reviewers, base branch, draft policy, task link format)
   2. the repo's PR template (`.github/pull_request_template.md`,
      `.github/PULL_REQUEST_TEMPLATE/`, or `docs/`)
   3. the defaults in this skill

   A source can define only some parts. Take each part from the first
   source that defines it. Record which source each part came from.

3. **Check the commits.** Run `git log <base_commit>..HEAD`. Write each
   commit message problem as an `NA-n` row in `Needs attention`. By hand,
   also ask the user. Never rewrite history without the user's yes.

4. **Write the title.**
   - Use the convention from step 2.
   - Default: `<type>: <summary> (<task-id>)`, for example
     `feat: retry failed orders with backoff (PROJ-123)`.
     Type is one of `feat`, `fix`, `refactor`, `docs`, `test`, `chore`.
   - 72 characters or fewer. Imperative mood. No period at the end.

5. **Write the description.** Use the convention from step 2, or the
   default `assets/pr-body.md`. Fill it from the artifacts:
   - what changed and why, in the reviewer's terms
   - each `active` AC with the test that proves it
   - how to verify, as exact steps and commands
   - deviations, verify notes and "Not planned" items, if any

   Follow the writing rules below. Do not paste the artifacts. Do not
   link to `.agents/work/`: it is not in the repo.

6. **Prepare `pr.md`.** Fill `assets/pr.md` with `status: prepared`,
   `review: pending`, an empty `approval` and the full hash of `HEAD` in
   `head_commit`. `Description` is the last section. On a re-run or
   feedback, increment `version`, set `status: prepared` and
   `review: pending`, empty `approval` and `failure`, update
   `head_commit`, and add a changelog row.

7. **Stop or show.** In a prepare run without a user in the session,
   report `pr.md` and stop. Push nothing and open nothing. Otherwise,
   show the title, base branch, labels, reviewers, draft or ready, and
   the full description. Wait for the user's yes. Apply their changes and
   show again until they approve.

8. **Push and open.** Only after the user's yes in the chat, or in an
   open run of `pear`. Do these in order:
   1. **Check the commit.** If the branch `HEAD` is not `head_commit`,
      push nothing and record the failure.
   2. **Look for the pull request.** Look for open and merged pull
      requests of the branch. If one has the same title, description,
      base and commit, record it and stop. If an open one has other
      content, record a failure with its URL.
   3. **Push and open.** Push with upstream tracking. Copy the text below
      `## Description` to a temporary file with a command. Give that file
      to the host tool. Do not write the text again. Open the PR as a
      draft, unless the user or `AGENTS.md` says ready. Add labels and
      reviewers from the conventions.
   4. **Check the pull request.** Read the pull request back from the
      host. If the title, description, base, state, labels or reviewers
      differ from `pr.md`, record a failure with the URL.

9. **Record.** Change only `status`, `pr_url`, `pr_number` and
   `failure`. For success, set `status: complete`. For a failure, set
   `status: failed` and a `failure` of one line in double quotes. Then
   report the PR URL and its state. Do not watch, reply to or change the
   PR after this.

## Writing rules

Apply these unless `AGENTS.md` defines other rules for PRs.

- **Descriptions:** short sentences, 25 words or fewer. Active voice.
  One idea in each sentence. No filler ("This PR aims to...").
- **"How to verify" steps:** one instruction in each step, imperative,
  20 words or fewer. Put a condition before the instruction.
  Code, paths and commands exactly as they are, in backticks.
- Use the same name for the same thing as the code does.

## Fail Loud

Stop, keep what exists, and report what failed and what is needed:

- The push is rejected (for example, the remote branch has other commits).
- The git host refuses the PR or returns an error.
- An open PR for this branch appears during the run.

## Rules

- Never force-push, rewrite history, merge, or push to the base branch.
- Never run a destructive or forced git command. This includes any
  `--force` or `-f` flag, `push --force-with-lease`, `reset --hard`,
  `clean -f`, `checkout -- .`, `restore .`, `stash drop`, `stash clear`,
  `branch -D`, `rebase`, `commit --amend` and `filter-branch`.
  If the work seems to need one, stop and ask the user.
- Never enable auto-merge.
- Never open the PR before the user approves the title and description.
- Never write `review: approved` or `approval`. Never push or open a
  pull request without the user's yes in the chat or an open run of
  `pear`.
- Never include any secret information.
- Include only what a reviewer needs. No internal notes, secrets or
  private details from the task source.
- One task, one PR. Do not add changes that are not on the task branch.
