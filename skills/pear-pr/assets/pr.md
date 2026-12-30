---
task_id: PROJ-123
phase: pr
version: 1
based_on_verify_version: 1
status: prepared             # prepared | complete | failed
review: pending              # pending | approved, only pear writes approved
approval:                    # only pear writes this field
head_commit: f7a8b9c0123456789abcdef0123456789abcdef0  # full hash of the branch HEAD
base: main
head: feature/PROJ-123
state: draft                 # draft | ready
labels: []
reviewers: []
pr_url:                      # only when status is complete
pr_number:                   # only when status is complete
failure:                     # one line, only when status is failed
created_at: 2026-12-19T10:00:00Z
model: claude-sonnet-5-5
---

# PR: <task title>

## Conventions used

| Part | Source |
|------|--------|
| Title format | AGENTS.md / repo PR template / skill default |
| Description sections | AGENTS.md / repo PR template / skill default |
| Labels | ... |
| Reviewers | ... |
| Base branch | ... |

## Needs attention

<What the user must know before the approval. Write "None." if empty.>

| ID | Item | Needed |
|----|------|--------|
| NA-1 | Commit `f7a8b9c` does not follow the commit format. | Accept it, or change the message by hand. |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Pull request prepared |

## Title

`feat: retry failed orders with backoff (PROJ-123)`

## Description

<The full description text. This section is always the last one. All text
below the heading is the description, also its own headings.>
