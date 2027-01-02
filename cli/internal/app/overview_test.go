package app_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

const ovTaskID = "task-one"

func ovIngest() string {
	return ovIngestWith("pass", 0, 0, "", "None.")
}

func ovIngestWith(gate string, openQ, blockingQ int, source, questions string) string {
	sourceLine := ""
	if source != "" {
		sourceLine = "source: " + source + "\n"
	}
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\n%sstatus: complete\ngate: %s\nopen_questions: %d\nblocking_questions: %d\nassumptions: 0\ntask_title: \"Task %s\"\n---\n\n# Ingest\n\n## Dependencies and blockers\n\nNone.\n\n## Open questions\n\n%s\n\n## Assumptions\n\n%s\n",
		ovTaskID, sourceLine, gate, openQ, blockingQ, ovTaskID, questions, "None.")
}

func ovResearch() string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n\n# Research\n\n## Open questions\n\nNone.\n\n## Assumptions check\n\nNone.\n",
		ovTaskID)
}

func ovDecisionsRows(n int) string {
	var b strings.Builder
	b.WriteString("| ID | Decision | Proposal | Reason |\n|----|----------|----------|--------|\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "| DR-%d | Decision %d | Proposal %d | Reason %d |\n", i, i, i, i)
	}
	return b.String()
}

func ovPlan(review string, decisions, phases, steps int, decisionsBody string) string {
	if decisionsBody == "" {
		decisionsBody = "None."
	}
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: %s\ndecisions_for_review: %d\nphases: %d\nsteps: %d\n---\n\n# Plan\n\n## Decisions for review\n\n%s\n\n## Phases and steps\n\nNone.\n",
		ovTaskID, review, decisions, phases, steps, decisionsBody)
}

func ovImplement(status, gate, branch, base string, done, total int, commits []string) string {
	commitsField := "commits: []"
	if len(commits) > 0 {
		var b strings.Builder
		b.WriteString("commits:\n")
		for _, c := range commits {
			fmt.Fprintf(&b, "  - %s\n", c)
		}
		commitsField = strings.TrimSuffix(b.String(), "\n")
	}
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: %s\ngate: %s\nbranch: %s\nbase_commit: %s\n%s\nsteps_total: %d\nsteps_done: %d\ndeviations: 0\n---\n\n# Implement\n\n## Phase verification\n\nNone.\n\n## Gate\n\nNone.\n\n## Deviations\n\nNone.\n",
		ovTaskID, status, gate, branch, base, commitsField, total, done)
}

func ovVerify(verdict, returnsTo string, noGoCount, blockers, notes int, verifiedCommit, criteriaBody string) string {
	if criteriaBody == "" {
		criteriaBody = "None."
	}
	fields := fmt.Sprintf("status: complete\nverdict: %s\n", verdict)
	switch verdict {
	case "NO_GO":
		fields += fmt.Sprintf("returns_to: %s\nblockers: %d\nno_go_count: %d\n", returnsTo, blockers, noGoCount)
	case "GO":
		fields += fmt.Sprintf("blockers: %d\nnotes: %d\nverified_commit: %s\n", blockers, notes, verifiedCommit)
	case "SKIPPED":
		fields += "skipped_by: user\n"
	}
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\n%s---\n\n# Verify\n\n## Acceptance criteria\n\n%s\n\n## Findings\n\n%s\n",
		ovTaskID, fields, criteriaBody, "None.")
}

func ovPRPrepared(headCommit, base string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: prepared\nreview: pending\napproval:\nhead_commit: %s\nbase: %s\nhead: %s\nstate: draft\nlabels: []\nreviewers: []\npr_url:\npr_number:\nfailure:\n---\n\n# PR: Title\n\n## Needs attention\n\nNone.\n\n## Title\n\n`feat: test`\n\n## Description\n\nThe description.\n", ovTaskID, headCommit, base, "feat/"+ovTaskID)
}

func ovPRFailed(failure string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: failed\nfailure: %s\n---\n\n## Needs attention\n\nNone.\n", ovTaskID, failure)
}

func ovPRComplete(url string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: complete\npr_url: %s\n---\n", ovTaskID, url)
}

func ovRead(t *testing.T, root string) app.Overview {
	t.Helper()
	r := app.NewOverviewReader(root, ovTaskID)
	ov, err := r.Read(context.Background())
	require.NoError(t, err)
	return ov
}

func ovPhase(t *testing.T, ov app.Overview, phase artifact.Phase) app.PhaseResult {
	t.Helper()
	for _, p := range ov.Phases {
		if p.Phase == phase {
			return p
		}
	}
	t.Fatalf("phase %s not in overview", phase)
	return app.PhaseResult{}
}

func findPage(t *testing.T, ov app.Overview, phase artifact.Phase) app.PhasePage {
	t.Helper()
	for _, page := range ov.Pages {
		if page.Phase == phase {
			return page
		}
	}
	t.Fatalf("page %s not in overview", phase)
	return app.PhasePage{}
}

func ovRepoBranch(t *testing.T) (root, base, tip string) {
	t.Helper()
	root = listRepo(t)
	base = commitFile(t, root, "base.txt", "base")
	runGit(t, root, "checkout", "-b", "feat/"+ovTaskID)
	tip = commitFile(t, root, "change.txt", "change")
	return root, base, tip
}

func TestOverviewNeeds(t *testing.T) {
	t.Run("7 open decisions", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": ovResearch(),
			"plan.md":     ovPlan("pending", 7, 5, 26, ovDecisionsRows(7)),
		})

		ov := ovRead(t, root)

		assert.Equal(t, 7, ov.NeedTotal)
		assert.Equal(t, 2, ov.More)
		assert.Equal(t, "What needs you", ov.NeedTitle)
		require.Len(t, ov.Needs, 5)
		for i := range 5 {
			assert.Equal(t, fmt.Sprintf("DR-%d", i+1), ov.Needs[i].ID)
			assert.Equal(t, fmt.Sprintf("Decision %d", i+1), ov.Needs[i].Text)
			assert.False(t, ov.Needs[i].Problem)
		}
		assert.Equal(t, "plan needs your review, 7 decisions", ov.State)
	})

	t.Run("5 open decisions", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": ovResearch(),
			"plan.md":     ovPlan("pending", 5, 1, 1, ovDecisionsRows(5)),
		})

		ov := ovRead(t, root)

		assert.Equal(t, 5, ov.NeedTotal)
		assert.Equal(t, 0, ov.More)
		require.Len(t, ov.Needs, 5)
		assert.Equal(t, "plan needs your review, 5 decisions", ov.State)
	})

	t.Run("0 open decisions", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": ovResearch(),
			"plan.md":     ovPlan("pending", 0, 0, 0, ""),
		})

		ov := ovRead(t, root)

		assert.Equal(t, 0, ov.NeedTotal)
		assert.Equal(t, 0, ov.More)
		assert.Empty(t, ov.Needs)
		assert.Equal(t, "plan needs your review", ov.State)
	})

	t.Run("commit after verify is not verified", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		id := "task-one"
		newTip := commitFile(t, root, "later.txt", "later")
		require.NotEqual(t, tip, newTip)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, []string{tip}),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
		})

		ov := ovRead(t, root)

		assert.Equal(t, "Commits that are not verified", ov.NeedTitle)
		assert.Equal(t, 1, ov.NeedTotal)
		require.Len(t, ov.Needs, 1)
		assert.Equal(t, newTip[:7], ov.Needs[0].ID)
		assert.Equal(t, "later (you)", ov.Needs[0].Text)
		assert.Equal(t, "verify GO, needs your review, 1 unverified commit", ov.State)
	})

	t.Run("failed commands and deviations", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		impl := `---
task_id: task-one
phase: implement
version: 1
based_on_plan_version: 1
status: failed
gate: fail
branch: feat/task-one
base_commit: a1b2c3d
commits: []
steps_total: 2
steps_done: 1
deviations: 1
---

# Implement

## Phase verification

| Phase | Command | Result |
|-------|---------|--------|
| P-1 | ` + "`go test ./...`" + ` | fail |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Tests | ` + "`go test ./...`" + ` | 1 | failing |

## Deviations

| ID | Step | What happened | Needed |
|----|------|---------------|--------|
| DV-1 | S-1 | broke the build | fix it |
`
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": impl,
		})

		ov := ovRead(t, root)

		assert.Equal(t, "What needs you", ov.NeedTitle)
		assert.Equal(t, 3, ov.NeedTotal)
		require.Len(t, ov.Needs, 3)
		assert.Equal(t, "P-1", ov.Needs[0].ID)
		assert.Equal(t, "go test ./...", ov.Needs[0].Text)
		assert.Equal(t, "Tests", ov.Needs[1].ID)
		assert.Equal(t, "DV-1", ov.Needs[2].ID)
		assert.Equal(t, "implement failed, 3 items", ov.State)
	})

	t.Run("failure text is one item", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		id := "task-one"
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
			"pr.md":        ovPRFailed("push rejected"),
		})

		ov := ovRead(t, root)

		assert.Equal(t, "What needs you", ov.NeedTitle)
		assert.Equal(t, 1, ov.NeedTotal)
		require.Len(t, ov.Needs, 1)
		assert.Equal(t, "Failure", ov.Needs[0].ID)
		assert.Equal(t, "push rejected", ov.Needs[0].Text)
		assert.Equal(t, "pr failed, 1 item", ov.State)
	})

	t.Run("section that cannot be read", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": ovResearch(),
			"plan.md":     ovPlan("pending", 1, 0, 0, "| ID | Decision |\n|----|----------|\n| DR-1 | Decision |\n"),
		})

		ov := ovRead(t, root)

		assert.Equal(t, 0, ov.NeedTotal)
		require.Len(t, ov.Needs, 1)
		assert.True(t, ov.Needs[0].Problem)
		assert.Equal(t, "Decisions for review", ov.Needs[0].ID)
		assert.Contains(t, ov.Needs[0].Text, "no table with the columns")
		assert.Equal(t, "plan needs your review", ov.State)
	})

	t.Run("missing branch has no needs", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/missing", "a1b2c3d", 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, "a1b2c3d", ""),
		})

		ov := ovRead(t, root)

		assert.Empty(t, ov.Needs)
		assert.Equal(t, 0, ov.NeedTotal)
		assert.Equal(t, "branch missing", ov.State)
	})
}

func TestOverviewNextAction(t *testing.T) {
	const id = "task-one"
	cases := []struct {
		name    string
		setup   func(t *testing.T) (string, string)
		state   string
		symbol  pipeline.State
		detail  string
		current artifact.Phase
		gate    pipeline.GateKind
	}{
		{
			name: "unreadable artifact",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				listWrite(t, root, id, map[string]string{
					"ingest.md": ovIngest(),
					"plan.md":   "---\ntask_id: task-one\n",
				})
				return root, filepath.Join(root, ".agents", "work", id)
			},
			state:  `cannot read plan.md: no frontmatter between two "---" lines`,
			symbol: pipeline.StateFailed,
		},
		{
			name: "run action",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				listWrite(t, root, id, map[string]string{"ingest.md": ovIngest()})
				return root, filepath.Join(root, ".agents", "work", id)
			},
			state:   "Ready. research is next.",
			symbol:  pipeline.StateNotStarted,
			detail:  "",
			current: artifact.PhaseResearch,
		},
		{
			name: "open action",
			setup: func(t *testing.T) (string, string) {
				root, base, tip := ovRepoBranch(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
					"pr.md":        ovPRPrepared(tip, "main"),
				})
				approvePRFile(t, dir)
				return root, dir
			},
			state:   "Ready. pull request is next.",
			symbol:  pipeline.StateNotStarted,
			detail:  "",
			current: artifact.PhasePR,
		},
		{
			name: "done action",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, "a1b2c3d", 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, "a1b2c3d", ""),
					"pr.md":        ovPRComplete("https://example.com/pull/1"),
				})
				return root, dir
			},
			state:   "Done. The pull request is open.",
			symbol:  pipeline.StateDone,
			detail:  "",
			current: artifact.PhasePR,
		},
		{
			name: "questions gate",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				questions := "| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| Q-1 | Which one? | yes | PO |\n"
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md": ovIngestWith("block", 1, 1, "", questions),
				})
				return root, dir
			},
			state:   "ingest blocked, 1 question",
			symbol:  pipeline.StateNeedsReview,
			detail:  "1 open question",
			current: artifact.PhaseIngest,
			gate:    pipeline.GateQuestions,
		},
		{
			name: "plan review",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":   ovIngest(),
					"research.md": ovResearch(),
					"plan.md":     ovPlan("pending", 1, 2, 3, ovDecisionsRows(1)),
				})
				return root, dir
			},
			state:   "plan needs your review, 1 decision",
			symbol:  pipeline.StateNeedsReview,
			detail:  "1 open decision · 2 phases · 3 steps",
			current: artifact.PhasePlan,
			gate:    pipeline.GatePlanReview,
		},
		{
			name: "failed gate",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("failed", "fail", "feat/"+id, "a1b2c3d", 1, 2, nil),
				})
				return root, dir
			},
			state:   "implement failed",
			symbol:  pipeline.StateFailed,
			detail:  "1 of 2 steps · gate fails",
			current: artifact.PhaseImplement,
			gate:    pipeline.GateFailed,
		},
		{
			name: "no go",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, "a1b2c3d", 1, 1, nil),
					"verify.md":    ovVerify("NO_GO", "plan", 1, 0, 0, "", ""),
				})
				return root, dir
			},
			state:   "verify gave NO_GO, back to plan",
			symbol:  pipeline.StateFailed,
			detail:  "NO_GO",
			current: artifact.PhasePlan,
			gate:    pipeline.GateNoGo,
		},
		{
			name: "repeated no go",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, "a1b2c3d", 1, 1, nil),
					"verify.md":    ovVerify("NO_GO", "implement", 2, 0, 0, "", ""),
				})
				return root, dir
			},
			state:   "verify gave NO_GO again",
			symbol:  pipeline.StateFailed,
			detail:  "NO_GO",
			current: artifact.PhaseVerify,
			gate:    pipeline.GateRepeatedNoGo,
		},
		{
			name: "branch missing",
			setup: func(t *testing.T) (string, string) {
				root := listRepo(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/missing", "a1b2c3d", 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, "a1b2c3d", ""),
				})
				return root, dir
			},
			state:   "branch missing",
			symbol:  pipeline.StateNeedsReview,
			detail:  "out of date: the branch feat/missing in implement.md does not exist",
			current: artifact.PhaseVerify,
			gate:    pipeline.GateBranchMissing,
		},
		{
			name: "final review",
			setup: func(t *testing.T) (string, string) {
				root, base, tip := ovRepoBranch(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
				})
				return root, dir
			},
			state:   "verify GO, needs your review",
			symbol:  pipeline.StateNeedsReview,
			detail:  "GO",
			current: artifact.PhaseVerify,
			gate:    pipeline.GateFinalReview,
		},
		{
			name: "pr failed",
			setup: func(t *testing.T) (string, string) {
				root, base, tip := ovRepoBranch(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
					"pr.md":        ovPRFailed(""),
				})
				return root, dir
			},
			state:   "pr failed",
			symbol:  pipeline.StateFailed,
			detail:  "failed",
			current: artifact.PhasePR,
			gate:    pipeline.GatePRFailed,
		},
		{
			name: "pr review",
			setup: func(t *testing.T) (string, string) {
				root, base, tip := ovRepoBranch(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
					"pr.md":        ovPRPrepared(tip, "main"),
				})
				return root, dir
			},
			state:   "pr needs your approval",
			symbol:  pipeline.StateNeedsReview,
			detail:  "prepared, not open yet",
			current: artifact.PhasePR,
			gate:    pipeline.GatePRReview,
		},
		{
			name: "open failed",
			setup: func(t *testing.T) (string, string) {
				root, base, tip := ovRepoBranch(t)
				dir := listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
					"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
					"pr.md":        ovPRPrepared(tip, "main"),
				})
				approvePRFile(t, dir)
				editPR(t, dir, "status: prepared", "status: failed")
				return root, dir
			},
			state:   "pull request not opened",
			symbol:  pipeline.StateFailed,
			detail:  "failed",
			current: artifact.PhasePR,
			gate:    pipeline.GateOpenFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, dir := tc.setup(t)
			ov := ovRead(t, root)

			assert.Equal(t, tc.state, ov.State)
			assert.Equal(t, tc.symbol, ov.Symbol)
			assert.Equal(t, tc.detail, ov.Detail)
			assert.Equal(t, tc.current, ov.Current)
			assert.Equal(t, tc.gate, ov.Gate)

			_, status, notCompared, err := app.New(&run.Runner{Root: root, Dir: dir}).State(context.Background())
			if ov.Broken != "" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, notCompared, ov.NotCompared)
			assert.Equal(t, status.Next.Gate, ov.Gate)
			choices := status.Next.Choices()
			var want []string
			for _, choice := range choices {
				want = append(want, choice.Label())
			}
			assert.Equal(t, want, ov.Choices)
		})
	}
}

func TestOverviewSpecChange(t *testing.T) {
	const id = "task-one"
	setupSpec := func(t *testing.T, specText, sourceText, source string) string {
		t.Helper()
		root := listRepo(t)
		if sourceText != "" {
			require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(root, "specs", "task.md"), []byte(sourceText), 0o644))
		}
		listWrite(t, root, id, map[string]string{
			"spec.md":     specText,
			"ingest.md":   ovIngestWith("pass", 0, 0, source, "None."),
			"research.md": ovResearch(),
			"plan.md":     ovPlan("approved", 0, 0, 0, ""),
		})
		return root
	}

	t.Run("changed spec names the phases", func(t *testing.T) {
		root := setupSpec(t, "the old spec\n", "the new spec\n", "file:specs/task.md")

		ov := ovRead(t, root)

		assert.Equal(t, "The spec changed. These phases run again: ingest, research, plan.", ov.Notice)
		assert.Equal(t, pipeline.StateOutOfDate, ovPhase(t, ov, artifact.PhaseIngest).State)
		assert.Equal(t, pipeline.StateOutOfDate, ovPhase(t, ov, artifact.PhaseResearch).State)
		assert.Equal(t, pipeline.StateOutOfDate, ovPhase(t, ov, artifact.PhasePlan).State)
	})

	t.Run("changed status field gives no notice", func(t *testing.T) {
		old := "---\ntitle: x\nstatus: in-progress\n---\nbody\n"
		next := "---\ntitle: x\nstatus: done\n---\nbody\n"
		root := setupSpec(t, next, old, "file:specs/task.md")

		ov := ovRead(t, root)

		assert.Empty(t, ov.Notice)
	})

	t.Run("source that is not a file", func(t *testing.T) {
		root := setupSpec(t, "the spec\n", "", "tracker:123")

		ov := ovRead(t, root)

		assert.Empty(t, ov.Notice)
		assert.NotEmpty(t, ov.NotCompared)
		assert.Contains(t, ov.NotCompared, "not a file")
	})
}

func TestOverviewPhaseResults(t *testing.T) {
	const id = "task-one"
	t.Run("ingest counts", func(t *testing.T) {
		root := listRepo(t)
		ingest := `---
task_id: task-one
phase: ingest
version: 1
status: complete
gate: pass
open_questions: 1
blocking_questions: 0
assumptions: 2
---

## Acceptance criteria

| ID | Criterion (verbatim) | Status | Testable | Note |
|----|----------------------|--------|----------|------|
| AC-1 | First | active | yes | |
| AC-2 | Second | active | yes | |

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| Q-1 | One? | no | PO |

## Assumptions

| ID | Assumption | Why | Risk if wrong |
|----|------------|-----|---------------|
| A-1 | One | why | low |
| A-2 | Two | why | high |
`
		listWrite(t, root, id, map[string]string{"ingest.md": ingest})
		ov := ovRead(t, root)
		assert.Equal(t, "2 criteria · 1 open question · 2 assumptions", ovPhase(t, ov, artifact.PhaseIngest).Result)
	})

	t.Run("resolved questions are not open", func(t *testing.T) {
		root := listRepo(t)
		ingest := `---
task_id: task-one
phase: ingest
version: 1
status: complete
gate: pass
open_questions: 0
blocking_questions: 0
assumptions: 1
---

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| Q-1 | First? | no, resolved | PO |
| Q-2 | Second? | yes, resolved | PO |

## Assumptions

| ID | Assumption | Why | Risk if wrong |
|----|------------|-----|---------------|
| A-1 | One | why | low |
`
		listWrite(t, root, id, map[string]string{"ingest.md": ingest})
		ov := ovRead(t, root)
		assert.Equal(t, "1 assumption", ovPhase(t, ov, artifact.PhaseIngest).Result)
	})

	t.Run("research counts", func(t *testing.T) {
		root := listRepo(t)
		research := `---
task_id: task-one
phase: research
version: 1
based_on_ingest_version: 1
status: complete
gate: pass
blocking_questions: 1
contradicted_assumptions: 1
---

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| RQ-1 | Block? | yes | PO |

## Assumptions check

| Ingest ID | Status | Evidence |
|-----------|--------|----------|
| A-1 | contradicted | code |

## Constraints

| ID | Constraint | Source | Applies to |
|----|------------|--------|------------|
| C-1 | One | ADR | AC-1 |
| C-2 | Two | ADR | AC-2 |

## Risks

| ID | Risk | Evidence | Impact |
|----|------|----------|--------|
| R-1 | One | code | low |
`
		listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": research,
		})
		ov := ovRead(t, root)
		assert.Equal(t, "1 blocking question · 1 contradicted assumption · 2 constraints · 1 risk", ovPhase(t, ov, artifact.PhaseResearch).Result)
	})

	t.Run("research resolved question is not blocking", func(t *testing.T) {
		root := listRepo(t)
		ingest := strings.Replace(ovIngest(), "assumptions: 0", "assumptions: 1", 1)
		ingest = strings.Replace(ingest, "## Assumptions\n\nNone.", "## Assumptions\n\n| ID | Assumption | Why | Risk if wrong |\n|----|------------|-----|---------------|\n| A-1 | One | why | low |", 1)
		research := `---
task_id: task-one
phase: research
version: 1
based_on_ingest_version: 1
status: complete
gate: pass
blocking_questions: 0
contradicted_assumptions: 0
---

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| RQ-1 | Resolved? | yes, resolved | PO |

## Constraints

| ID | Constraint | Source | Applies to |
|----|------------|--------|------------|
| C-1 | One | ADR | AC-1 |
`
		listWrite(t, root, id, map[string]string{"ingest.md": ingest, "research.md": research})
		ov := ovRead(t, root)
		assert.Equal(t, "1 constraint", ovPhase(t, ov, artifact.PhaseResearch).Result)
	})

	t.Run("plan pending and approved", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			review   string
			decision int
			want     string
		}{
			{name: "pending", review: "pending", decision: 7, want: "7 open decisions · 5 phases · 26 steps"},
			{name: "approved", review: "approved", decision: 7, want: "approved · 5 phases · 26 steps"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				root := listRepo(t)
				listWrite(t, root, id, map[string]string{
					"ingest.md":   ovIngest(),
					"research.md": ovResearch(),
					"plan.md":     ovPlan(tc.review, tc.decision, 5, 26, ovDecisionsRows(tc.decision)),
				})
				ov := ovRead(t, root)
				assert.Equal(t, tc.want, ovPhase(t, ov, artifact.PhasePlan).Result)
			})
		}
	})

	t.Run("implement results", func(t *testing.T) {
		cases := []struct {
			name    string
			status  string
			gate    string
			done    int
			total   int
			commits []string
			want    string
		}{
			{name: "pass", status: "complete", gate: "pass", done: 48, total: 48, commits: []string{"aaaaaaa", "bbbbbbb"}, want: "48 of 48 steps · 2 commits · gate passes"},
			{name: "fail with zero done", status: "failed", gate: "fail", done: 0, total: 3, want: "0 of 3 steps · gate fails"},
			{name: "no steps and not run", status: "in_progress", gate: "not_run", done: 0, total: 0, want: "gate not run"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root := listRepo(t)
				listWrite(t, root, id, map[string]string{
					"ingest.md":    ovIngest(),
					"research.md":  ovResearch(),
					"plan.md":      ovPlan("approved", 0, 0, 0, ""),
					"implement.md": ovImplement(tc.status, tc.gate, "feat/"+id, "a1b2c3d", tc.done, tc.total, tc.commits),
				})
				ov := ovRead(t, root)
				assert.Equal(t, tc.want, ovPhase(t, ov, artifact.PhaseImplement).Result)
			})
		}
	})

	t.Run("verify results", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		criteria := "| AC | Verdict | Notes |\n|----|---------|-------|\n| AC-1 | met | ok |\n| AC-2 | met | ok |\n| AC-3 | gone | |\n"
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 1, 2, tip, criteria),
		})
		ov := ovRead(t, root)
		assert.Equal(t, "GO · 2 of 2 criteria met · 1 blocker · 2 notes", ovPhase(t, ov, artifact.PhaseVerify).Result)
	})

	t.Run("verify skipped", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, "a1b2c3d", 1, 1, nil),
			"verify.md":    ovVerify("SKIPPED", "", 0, 0, 0, "", ""),
		})
		ov := ovRead(t, root)
		assert.Equal(t, "SKIPPED", ovPhase(t, ov, artifact.PhaseVerify).Result)
	})

	t.Run("verify criteria cannot be read", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		bad := "| Wrong | Table |\n|-------|-------|\n| x | y |\n"
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, bad),
		})
		ov := ovRead(t, root)
		assert.Equal(t, "GO · cannot read the criteria", ovPhase(t, ov, artifact.PhaseVerify).Result)
	})

	t.Run("pr results", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		files := map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
		}
		files["pr.md"] = ovPRPrepared(tip, "main")
		dir := listWrite(t, root, id, files)
		ov := ovRead(t, root)
		assert.Equal(t, "prepared, not open yet", ovPhase(t, ov, artifact.PhasePR).Result)

		require.NoError(t, os.WriteFile(filepath.Join(dir, "pr.md"), []byte(ovPRComplete("https://example.com/pull/1")), 0o644))
		ov = ovRead(t, root)
		assert.Equal(t, "pull request open", ovPhase(t, ov, artifact.PhasePR).Result)

		require.NoError(t, os.WriteFile(filepath.Join(dir, "pr.md"), []byte(ovPRFailed("")), 0o644))
		ov = ovRead(t, root)
		assert.Equal(t, "failed", ovPhase(t, ov, artifact.PhasePR).Result)
	})

	t.Run("out of date reason", func(t *testing.T) {
		root := listRepo(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "specs", "task.md"), []byte("new\n"), 0o644))
		listWrite(t, root, id, map[string]string{
			"spec.md":   "old\n",
			"ingest.md": ovIngestWith("pass", 0, 0, "file:specs/task.md", "None."),
		})
		ov := ovRead(t, root)
		assert.Equal(t, "out of date: the task spec differs from spec.md", ovPhase(t, ov, artifact.PhaseIngest).Result)
	})

	t.Run("not started rules", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{"ingest.md": ovIngest()})
		ov := ovRead(t, root)
		assert.Equal(t, "ready to start", ovPhase(t, ov, artifact.PhaseResearch).Result)
		assert.Equal(t, "not started", ovPhase(t, ov, artifact.PhasePlan).Result)
	})

	t.Run("field that is not a whole number", func(t *testing.T) {
		root := listRepo(t)
		content := strings.Replace(ovIngest(), "open_questions: 0", "open_questions: many", 1)
		listWrite(t, root, id, map[string]string{"ingest.md": content})
		ov := ovRead(t, root)
		assert.Equal(t, "cannot read open_questions", ovPhase(t, ov, artifact.PhaseIngest).Result)
		assert.NotNil(t, findPage(t, ov, artifact.PhaseIngest).Outline.Sections[0].Problem)
	})
}

func TestOverviewChanges(t *testing.T) {
	const id = "task-one"
	baseFiles := func(base string) map[string]string {
		return map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
		}
	}

	t.Run("commits and size follow the branch", func(t *testing.T) {
		root, base, _ := ovRepoBranch(t)
		listWrite(t, root, id, baseFiles(base))
		r := app.NewOverviewReader(root, ovTaskID)

		ov, err := r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "feat/"+id, ov.Changes.Branch)
		assert.Equal(t, 1, ov.Changes.Commits)
		assert.Equal(t, git.DiffSize{Files: 1, Added: 1}, ov.Changes.Size)
		assert.False(t, ov.Changes.PullRequest)
		assert.Empty(t, ov.Changes.Problem)

		commitFile(t, root, "second.txt", "second")
		ov, err = r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, ov.Changes.Commits)
		assert.Equal(t, git.DiffSize{Files: 2, Added: 2}, ov.Changes.Size)
	})

	t.Run("no implement", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{"ingest.md": ovIngest()})
		ov := ovRead(t, root)
		assert.Equal(t, app.Changes{}, ov.Changes)
	})

	t.Run("missing branch", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, baseFiles("a1b2c3d"))
		ov := ovRead(t, root)
		assert.True(t, ov.Changes.Missing)
		assert.Equal(t, "feat/"+id, ov.Changes.Branch)
		assert.Equal(t, 0, ov.Changes.Commits)
		assert.Equal(t, git.DiffSize{}, ov.Changes.Size)
		assert.Empty(t, ov.Changes.Problem)
	})

	t.Run("base from pr.md", func(t *testing.T) {
		root, _, _ := ovRepoBranch(t)
		base := runGit(t, root, "rev-parse", "main")
		runGit(t, root, "checkout", "main")
		commitFile(t, root, "main.txt", "main")
		runGit(t, root, "checkout", "feat/"+id)
		runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "merge", "--no-edit", "main")
		tip := runGit(t, root, "rev-parse", "HEAD")
		files := baseFiles(base)
		files["verify.md"] = ovVerify("GO", "", 0, 0, 0, tip, "")
		files["pr.md"] = ovPRPrepared(tip, "main")
		listWrite(t, root, id, files)

		ov := ovRead(t, root)

		assert.Equal(t, "main", ov.Changes.Base)
		assert.True(t, ov.Changes.PullRequest)
		assert.Equal(t, git.DiffSize{Files: 1, Added: 1}, ov.Changes.Size)
	})

	t.Run("base that does not exist", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		files := baseFiles(base)
		files["verify.md"] = ovVerify("GO", "", 0, 0, 0, tip, "")
		files["pr.md"] = ovPRPrepared(tip, "missing-base")
		listWrite(t, root, id, files)

		ov := ovRead(t, root)

		assert.Equal(t, "missing-base", ov.Changes.Base)
		assert.False(t, ov.Changes.PullRequest)
		assert.Equal(t, git.DiffSize{Files: 1, Added: 1}, ov.Changes.Size)
		assert.Empty(t, ov.Changes.Problem)
	})

	t.Run("wrong base_commit", func(t *testing.T) {
		root, _, _ := ovRepoBranch(t)
		listWrite(t, root, id, baseFiles("deadbee"))
		ov := ovRead(t, root)
		assert.NotEmpty(t, ov.Changes.Problem)
		assert.Contains(t, ov.Changes.Problem, "deadbee")
		assert.NotEmpty(t, ov.State)
	})
}

func TestOverviewFollowsTask(t *testing.T) {
	const id = "task-one"
	t.Run("follows files and commits", func(t *testing.T) {
		root, base, _ := ovRepoBranch(t)
		dir := listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
		})
		logPath := listInstallFakeGit(t)
		r := app.NewOverviewReader(root, ovTaskID)

		ov, err := r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, ov.Changes.Commits)

		resetLog(t, logPath)
		ov, err = r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 0, countGitLines(t, logPath), "a read without a change calls no git")
		assert.Equal(t, 1, ov.Changes.Commits)

		commitFile(t, root, "second.txt", "second")
		ov, err = r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, ov.Changes.Commits)

		require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(strings.Replace(ovIngest(), `task_title: "Task task-one"`, `task_title: "Changed title"`, 1)), 0o644))
		ov, err = r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Changed title", ov.Title)

		require.NoError(t, os.RemoveAll(dir))
		_, err = r.Read(context.Background())
		require.Error(t, err)
	})

	t.Run("file change during a read is seen on the next read", func(t *testing.T) {
		root, base, _ := ovRepoBranch(t)
		dir := listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
		})
		realGit, err := exec.LookPath("git")
		require.NoError(t, err)
		bin := t.TempDir()
		script := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *"--verify"*"refs/heads/feat/%s"*)
    %q "$@"
    code=$?
    sed -i 's/Task task-one/Changed title/' %q
    exit $code
    ;;
esac
exec %q "$@"
`, id, realGit, filepath.Join(dir, "ingest.md"), realGit)
		require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755))
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		r := app.NewOverviewReader(root, ovTaskID)
		ov, err := r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Task task-one", ov.Title)

		ov, err = r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Changed title", ov.Title)
	})

	t.Run("new commit during a read is seen on the next read", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, []string{tip}),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
		})
		realGit, err := exec.LookPath("git")
		require.NoError(t, err)
		bin := t.TempDir()
		script := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *"--verify"*"refs/heads/feat/%s"*)
    %q "$@"
    code=$?
    printf 'later\n' > %q
    %q -C %q add later.txt
    %q -C %q -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m later >/dev/null
    exit $code
    ;;
esac
exec %q "$@"
`, id, realGit, filepath.Join(root, "later.txt"), realGit, root, realGit, root, realGit)
		require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755))
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		r := app.NewOverviewReader(root, ovTaskID)
		ov, err := r.Read(context.Background())
		require.NoError(t, err)
		assert.NotEqual(t, pipeline.StateOutOfDate, ovPhase(t, ov, artifact.PhaseVerify).State)

		ov, err = r.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, pipeline.StateOutOfDate, ovPhase(t, ov, artifact.PhaseVerify).State)
	})

	t.Run("problem is not remembered", func(t *testing.T) {
		root, _, _ := ovRepoBranch(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, "deadbee", 1, 1, nil),
		})
		logPath := listInstallFakeGit(t)
		r := app.NewOverviewReader(root, ovTaskID)
		_, err := r.Read(context.Background())
		require.NoError(t, err)

		resetLog(t, logPath)
		ov, err := r.Read(context.Background())
		require.NoError(t, err)
		assert.NotEmpty(t, ov.Changes.Problem)
		assert.Greater(t, countGitLines(t, logPath), 0, "a problem is read again")
	})
}

func TestOverviewSpecFile(t *testing.T) {
	const id = "task-one"
	t.Run("source in the project", func(t *testing.T) {
		root := listRepo(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "specs", "task.md"), []byte("project spec\n"), 0o644))
		listWrite(t, root, id, map[string]string{
			"spec.md":   "copy spec\n",
			"ingest.md": ovIngestWith("pass", 0, 0, "file:specs/task.md", "None."),
		})
		ov := ovRead(t, root)
		assert.Equal(t, filepath.Join(root, "specs", "task.md"), ov.Spec.Path)
		assert.Equal(t, "specs/task.md", ov.Spec.Name)
		assert.Equal(t, "project spec\n", ov.Spec.Text)
		assert.False(t, ov.Spec.Copy)
		assert.Empty(t, ov.Spec.Problem)
	})

	t.Run("source outside the project", func(t *testing.T) {
		root := listRepo(t)
		outside := filepath.Join(t.TempDir(), "outside.md")
		require.NoError(t, os.WriteFile(outside, []byte("outside spec\n"), 0o644))
		listWrite(t, root, id, map[string]string{
			"spec.md":   "copy spec\n",
			"ingest.md": ovIngestWith("pass", 0, 0, "file:"+outside, "None."),
		})
		ov := ovRead(t, root)
		assert.Equal(t, outside, ov.Spec.Path)
		assert.Equal(t, outside, ov.Spec.Name)
		assert.Equal(t, "outside spec\n", ov.Spec.Text)
		assert.False(t, ov.Spec.Copy)
	})

	t.Run("missing source uses the copy", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, id, map[string]string{
			"spec.md":   "copy spec\n",
			"ingest.md": ovIngestWith("pass", 0, 0, "file:specs/missing.md", "None."),
		})
		ov := ovRead(t, root)
		assert.Equal(t, filepath.Join(dir, "spec.md"), ov.Spec.Path)
		assert.Equal(t, ".agents/work/task-one/spec.md", ov.Spec.Name)
		assert.Equal(t, "copy spec\n", ov.Spec.Text)
		assert.True(t, ov.Spec.Copy)
	})

	t.Run("tracker link uses the copy", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, id, map[string]string{
			"spec.md":   "copy spec\n",
			"ingest.md": ovIngestWith("pass", 0, 0, "https://example.com/issue/1", "None."),
		})
		ov := ovRead(t, root)
		assert.Equal(t, filepath.Join(dir, "spec.md"), ov.Spec.Path)
		assert.True(t, ov.Spec.Copy)
	})

	t.Run("no ingest", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, id, map[string]string{"spec.md": "copy spec\n"})
		ov := ovRead(t, root)
		assert.Equal(t, filepath.Join(dir, "spec.md"), ov.Spec.Path)
		assert.True(t, ov.Spec.Copy)
		assert.Equal(t, "copy spec\n", ov.Spec.Text)
	})

	t.Run("no spec", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md": ovIngestWith("pass", 0, 0, "file:specs/missing.md", "None."),
		})
		ov := ovRead(t, root)
		assert.Empty(t, ov.Spec.Path)
		assert.Empty(t, ov.Spec.Name)
		assert.NotEmpty(t, ov.Spec.Problem)
	})
}

func TestOverviewUnreadable(t *testing.T) {
	const id = "task-one"
	t.Run("broken plan gives file reason and spec", func(t *testing.T) {
		root := listRepo(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "specs", "task.md"), []byte("the spec\n"), 0o644))
		listWrite(t, root, id, map[string]string{
			"ingest.md": ovIngestWith("pass", 0, 0, "file:specs/task.md", "None."),
			"plan.md":   "---\ntask_id: task-one\n",
		})

		ov := ovRead(t, root)

		assert.Equal(t, "plan.md", ov.Broken)
		assert.Equal(t, `cannot read plan.md: no frontmatter between two "---" lines`, ov.State)
		assert.Equal(t, pipeline.StateFailed, ov.Symbol)
		assert.Equal(t, "Task task-one", ov.Title)
		assert.Empty(t, ov.Detail)
		assert.Empty(t, ov.Phases)
		assert.Empty(t, ov.Needs)
		assert.Empty(t, ov.Choices)
		assert.Equal(t, app.Changes{}, ov.Changes)
		assert.Equal(t, "specs/task.md", ov.Spec.Name)
		assert.Equal(t, "the spec\n", ov.Spec.Text)
		assert.False(t, ov.Spec.Copy)
	})

	t.Run("broken ingest gives the copy", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, id, map[string]string{
			"spec.md":   "copy spec\n",
			"ingest.md": "---\ntask_id: task-one\n",
		})

		ov := ovRead(t, root)

		assert.Equal(t, "ingest.md", ov.Broken)
		assert.Contains(t, ov.State, "cannot read ingest.md: ")
		assert.Equal(t, pipeline.StateFailed, ov.Symbol)
		assert.Equal(t, filepath.Join(dir, "spec.md"), ov.Spec.Path)
		assert.Equal(t, "copy spec\n", ov.Spec.Text)
		assert.True(t, ov.Spec.Copy)
	})
}

func TestOverviewPhasePages(t *testing.T) {
	const id = "task-one"

	t.Run("plan review page", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": ovResearch(),
			"plan.md":     strings.Replace(ovPlan("pending", 1, 2, 3, ovDecisionsRows(1)), "version: 1", "version: 1\nmodel: test-model", 1),
		})
		ov := ovRead(t, root)
		require.Len(t, ov.Pages, 6)
		for i, phase := range artifact.Phases() {
			assert.Equal(t, phase, ov.Pages[i].Phase)
		}
		page := findPage(t, ov, artifact.PhasePlan)
		assert.True(t, page.Exists)
		assert.Equal(t, 1, page.Version)
		assert.Equal(t, "test-model", page.Model)
		assert.Equal(t, filepath.Join(dir, "plan.md"), page.Path)
		assert.Equal(t, "plan needs your review", page.State)
		assert.Equal(t, pipeline.StateNeedsReview, page.Symbol)
		assert.Equal(t, "Approve accepts every proposal that you leave as it is.", page.GateLine)
		assert.Equal(t, []string{"approve", "give feedback with pear-plan"}, page.Choices)
		assert.Equal(t, "Open decisions", page.Outline.Sections[0].Title)
		assert.Empty(t, page.Problem)
		assert.Empty(t, page.Raw)
	})

	t.Run("questions gate has the count for you", func(t *testing.T) {
		root := listRepo(t)
		questions := "| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| Q-1 | Which one? | yes | PO |\n"
		listWrite(t, root, id, map[string]string{
			"ingest.md": ovIngestWith("block", 1, 1, "", questions),
		})
		ov := ovRead(t, root)
		page := findPage(t, ov, artifact.PhaseIngest)
		assert.Equal(t, "ingest blocked, 1 question for you", page.State)
		assert.Equal(t, pipeline.StateNeedsReview, page.Symbol)
		assert.Equal(t, []string{"give feedback with pear-ingest"}, page.Choices)
	})

	t.Run("implement failed needs you", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("failed", "fail", "feat/"+id, "a1b2c3d", 1, 2, nil),
		})
		ov := ovRead(t, root)
		page := findPage(t, ov, artifact.PhaseImplement)
		assert.Equal(t, "implement failed, needs you", page.State)
		assert.Equal(t, pipeline.StateFailed, page.Symbol)
		assert.Equal(t, []string{"give feedback with pear-implement", "give feedback with pear-plan"}, page.Choices)
	})

	t.Run("passive states", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":   ovIngest(),
			"research.md": ovResearch(),
			"plan.md":     ovPlan("approved", 0, 0, 0, ""),
		})
		ov := ovRead(t, root)
		assert.Equal(t, "plan done", findPage(t, ov, artifact.PhasePlan).State)
		assert.Equal(t, "verify not started", findPage(t, ov, artifact.PhaseVerify).State)
	})

	t.Run("out of date warning", func(t *testing.T) {
		root := listRepo(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "specs", "task.md"), []byte("new\n"), 0o644))
		listWrite(t, root, id, map[string]string{
			"spec.md":   "old\n",
			"ingest.md": ovIngestWith("pass", 0, 0, "file:specs/task.md", "None."),
		})
		ov := ovRead(t, root)
		page := findPage(t, ov, artifact.PhaseIngest)
		assert.Equal(t, "ingest out of date", page.State)
		assert.Equal(t, "ingest is out of date: the task spec differs from spec.md", page.Warning)
	})

	t.Run("verify facts", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
		})
		ov := ovRead(t, root)
		page := findPage(t, ov, artifact.PhaseVerify)
		assert.Contains(t, page.Facts, "Verified commit  "+tip[:7])
		assert.Equal(t, "verify GO, needs your review", findPage(t, ov, artifact.PhaseVerify).State)

		root2 := listRepo(t)
		listWrite(t, root2, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, "a1b2c3d", 1, 1, nil),
			"verify.md":    ovVerify("NO_GO", "plan", 2, 1, 0, "", ""),
		})
		ov2 := ovRead(t, root2)
		page2 := findPage(t, ov2, artifact.PhaseVerify)
		assert.Contains(t, page2.Facts, "Returns to  plan")
		assert.Contains(t, page2.Facts, "NO_GO in a row  2")
	})

	t.Run("pr facts", func(t *testing.T) {
		root, base, tip := ovRepoBranch(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    ovIngest(),
			"research.md":  ovResearch(),
			"plan.md":      ovPlan("approved", 0, 0, 0, ""),
			"implement.md": ovImplement("complete", "pass", "feat/"+id, base, 1, 1, nil),
			"verify.md":    ovVerify("GO", "", 0, 0, 0, tip, ""),
			"pr.md":        ovPRPrepared(tip, "main"),
		})
		ov := ovRead(t, root)
		page := findPage(t, ov, artifact.PhasePR)
		assert.Contains(t, page.Facts, "Opens as  draft pull request, feat/task-one → main, 1 commit")
		assert.Equal(t, "pr needs your approval", page.State)
	})

	t.Run("broken task pages", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, id, map[string]string{
			"ingest.md": ovIngest(),
			"plan.md":   "---\ntask_id: task-one\n",
		})
		ov := ovRead(t, root)
		require.Len(t, ov.Pages, 6)
		broken := findPage(t, ov, artifact.PhasePlan)
		assert.Equal(t, `no frontmatter between two "---" lines`, broken.Problem)
		assert.Equal(t, "---\ntask_id: task-one\n", broken.Raw)
		assert.Equal(t, "plan", broken.State)
		assert.Empty(t, broken.Symbol)
		assert.Equal(t, "pear cannot tell the state, because it cannot read plan.md.", broken.Warning)
		assert.True(t, broken.Exists)

		ingest := findPage(t, ov, artifact.PhaseIngest)
		assert.Equal(t, "ingest", ingest.State)
		assert.Empty(t, ingest.Symbol)
		assert.Equal(t, "pear cannot tell the state, because it cannot read plan.md.", ingest.Warning)
		assert.NotEmpty(t, ingest.Outline.Sections)
		assert.Empty(t, ingest.Problem)
	})
}

func TestOverviewUnreadablePages(t *testing.T) {
	const id = "task-one"
	cases := []struct {
		name         string
		files        map[string]string
		brokenFile   string
		otherFile    string
		otherPhase   artifact.Phase
		problemMatch string
	}{
		{
			name: "broken frontmatter",
			files: map[string]string{
				"ingest.md": ovIngest(),
				"plan.md":   "---\ntask_id: task-one\n",
			},
			brokenFile: "plan.md", otherFile: "ingest.md", otherPhase: artifact.PhaseIngest,
			problemMatch: `no frontmatter between two "---" lines`,
		},
		{
			name: "missing field",
			files: map[string]string{
				"ingest.md": ovIngest(),
				"plan.md":   "---\ntask_id: task-one\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: pending\n---\n",
			},
			brokenFile: "plan.md", otherFile: "ingest.md", otherPhase: artifact.PhaseIngest,
			problemMatch: `field "decisions_for_review": missing value`,
		},
		{
			name: "version that is too new",
			files: map[string]string{
				"ingest.md":   ovIngest(),
				"research.md": strings.Replace(ovResearch(), "based_on_ingest_version: 1", "based_on_ingest_version: 2", 1),
			},
			brokenFile: "research.md", otherFile: "ingest.md", otherPhase: artifact.PhaseIngest,
			problemMatch: "is newer than version 1 of ingest.md",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := listRepo(t)
			listWrite(t, root, id, tc.files)
			ov := ovRead(t, root)
			require.Len(t, ov.Pages, 6)
			var broken, other app.PhasePage
			for _, page := range ov.Pages {
				if page.Phase.File() == tc.brokenFile {
					broken = page
				}
				if page.Phase == tc.otherPhase {
					other = page
				}
			}
			assert.Contains(t, broken.Problem, tc.problemMatch)
			assert.NotEmpty(t, broken.Raw)
			assert.Equal(t, string(broken.Phase), broken.State)
			assert.Empty(t, broken.Symbol)
			assert.Equal(t, "pear cannot tell the state, because it cannot read "+tc.brokenFile+".", broken.Warning)
			assert.Empty(t, other.Problem)
			assert.NotEmpty(t, other.Outline.Sections)
			assert.Equal(t, string(other.Phase), other.State)
			assert.Empty(t, other.Symbol)
			assert.Equal(t, "pear cannot tell the state, because it cannot read "+tc.brokenFile+".", other.Warning)
		})
	}
}
