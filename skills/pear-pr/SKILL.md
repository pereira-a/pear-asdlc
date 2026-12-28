---
name: pear-pr
description: Final phase of the agentic SDLC pipeline. After verification and human review, builds the pull request title and description from the pipeline artifacts, following the PR conventions in AGENTS.md or a default format, shows them for approval, pushes the branch and opens the PR. Records the result in .agents/work/{task-id}/pr.md. Use when a verified task is ready for a pull request.
metadata:
  pear_asdlc_phase: "pr"
  previous_phase: "pear-verify"
---

# PR

Open one pull request that a reviewer can understand without reading the
pipeline artifacts. This phase creates the PR. It does not react to reviews.

## Input

- A task ID with `verify.md` in `.agents/work/<task-id>/`.
- The user's go-ahead in chat, after their own review.

## Output

- The task branch pushed, and one pull request opened (draft by default).
- `.agents/work/<task-id>/pr.md`, built from `assets/pr.md`.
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
6. **Human review done.** The user said in this chat that they reviewed
   the change and want the PR.
7. **Branch ready.** The branch in `implement.md` is checked out,
   `git status` is clean, and no open PR exists for this branch.
8. **Git host reachable.** `AGENTS.md` names the git host and tool. If it
   does not, and the remote is on GitHub and `gh` is authenticated, use
   `gh`. Otherwise fail. Do not guess another tool.

## Steps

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

3. **Check the commits.** Run `git log <base_commit>..HEAD`. If commit
   messages do not follow `AGENTS.md`, report it and ask. Never rewrite
   history without the user's yes.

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

6. **Show and wait.** Show the title, base branch, labels, reviewers,
   draft or ready, and the full description. Wait for the user's yes.
   Apply their changes and show again until they approve.

7. **Push and open.** Push the branch with upstream tracking. Open the PR
   as a draft, unless the user or `AGENTS.md` says ready. Add labels and
   reviewers from the conventions.

8. **Record.** Fill `assets/pr.md`: URL, number, title, base, head,
   draft or ready, the convention sources, and the final description.

9. **Report and stop.** Give the PR URL and its state. Do not watch,
   reply to or change the PR after this.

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
- Never include any secret information.
- Include only what a reviewer needs. No internal notes, secrets or
  private details from the task source.
- One task, one PR. Do not add changes that are not on the task branch.
