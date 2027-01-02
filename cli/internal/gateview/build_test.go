package gateview_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func TestBuildQuestions(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "failed-task")
	task, docs := loadFixture(t, dir)

	t.Run("ingest", func(t *testing.T) {
		view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: artifact.PhaseIngest, Gate: pipeline.GateQuestions,
			Summary: "answer the questions", Reason: "1 blocking questions",
		}))

		assert.Equal(t, []string{"Blocking questions", "Blocking dependencies"}, titles(view.Needs))
		blocking := group(t, view.Needs, "Blocking questions")
		assert.True(t, blocking.Agent)
		require.Len(t, blocking.Entries, 1)
		assert.Equal(t, "Q-1", blocking.Entries[0].ID)
		assert.Equal(t, "Which schema version is mandatory?", blocking.Entries[0].Text)
		assert.Equal(t, []gateview.Field{{Label: "Who can answer", Text: "PO"}}, blocking.Entries[0].Fields)

		dependencies := group(t, view.Needs, "Blocking dependencies")
		require.Len(t, dependencies.Entries, 1)
		assert.Equal(t, "D-1", dependencies.Entries[0].ID)
		assert.Equal(t, "Core task", dependencies.Entries[0].Text)
		assert.Equal(t, []gateview.Field{{Label: "Status", Text: "in progress"}}, dependencies.Entries[0].Fields)

		assert.Equal(t, []string{"Summary", "Questions that do not block"}, titles(view.More))
		assert.Equal(t, "The ingest of the failed task waits for an answer.", group(t, view.More, "Summary").Text)
		other := group(t, view.More, "Questions that do not block")
		require.Len(t, other.Entries, 1)
		assert.Equal(t, "Q-2", other.Entries[0].ID)
		assert.Equal(t, []gateview.Field{{Label: "Who can answer", Text: "user"}}, other.Entries[0].Fields)

		assert.Empty(t, view.Warnings)
		assert.Equal(t, filepath.Join(dir, "ingest.md"), view.Artifact)
	})

	t.Run("research", func(t *testing.T) {
		view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: artifact.PhaseResearch, Gate: pipeline.GateQuestions,
			Summary: "answer the questions", Reason: "1 blocking questions, 1 contradicted assumptions",
		}))

		assert.Equal(t, []string{"Blocking questions", "Blocking dependencies", "Contradicted assumptions"}, titles(view.Needs))
		blocking := group(t, view.Needs, "Blocking questions")
		require.Len(t, blocking.Entries, 1)
		assert.Equal(t, "RQ-1", blocking.Entries[0].ID)
		assert.Equal(t, "Which schema does the task use?", blocking.Entries[0].Text)

		contradicted := group(t, view.Needs, "Contradicted assumptions")
		require.Len(t, contradicted.Entries, 1)
		assert.Equal(t, "A-1", contradicted.Entries[0].ID)
		assert.Equal(t, "The schema does not change.", contradicted.Entries[0].Text)
		assert.Equal(t, []gateview.Field{{Label: "Evidence", Text: "The schema changes in the current code."}}, contradicted.Entries[0].Fields)

		assert.Equal(t, []string{"Summary"}, titles(view.More))
		assert.Empty(t, view.Warnings)
		assert.Equal(t, filepath.Join(dir, "research.md"), view.Artifact)
	})
}

func TestBuildPlanReview(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "ran-task")
	task, docs := loadFixture(t, dir)
	view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
		Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan, Gate: pipeline.GatePlanReview,
		Summary: "review plan.md", Reason: "plan.md version 1 waits for approval",
	}))

	assert.Equal(t, []string{"Open decisions"}, titles(view.Needs))
	open := group(t, view.Needs, "Open decisions")
	require.Len(t, open.Entries, 1)
	assert.Equal(t, "DR-3", open.Entries[0].ID)
	assert.Equal(t, "Which output format do you want?", open.Entries[0].Text)
	assert.Equal(t, []gateview.Field{
		{Label: "Proposal", Text: "Plain text."},
		{Label: "Reason", Text: "It is readable in logs."},
	}, open.Entries[0].Fields)
	assert.True(t, open.LongFields)

	assert.Equal(t, []string{"Summary", "Approach", "Phases", "Decisions already made", "Assumptions", "Not planned"}, titles(view.More))
	for _, g := range append(append([]gateview.Group{}, view.Needs...), view.More...) {
		if g.Title == "Open decisions" {
			continue
		}
		assert.False(t, g.LongFields, g.Title)
	}

	approach := group(t, view.More, "Approach")
	assert.Contains(t, approach.Text, "The first paragraph of the approach.")
	assert.Equal(t, "plan.md has more: Detail: one, Detail: two", approach.Note)

	phases := group(t, view.More, "Phases")
	require.Len(t, phases.Entries, 3)
	assert.Equal(t, "P-2", phases.Entries[0].ID)
	assert.Equal(t, "Draw the view (2 steps)", phases.Entries[0].Text)
	assert.Equal(t, "P-1", phases.Entries[1].ID)
	assert.Equal(t, "Read the data (2 steps)", phases.Entries[1].Text)
	assert.Equal(t, "P-3", phases.Entries[2].ID)
	assert.Equal(t, "Write the documentation (v2, 1 step)", phases.Entries[2].Text)

	made := group(t, view.More, "Decisions already made")
	require.Len(t, made.Entries, 2)
	assert.Equal(t, "DR-1", made.Entries[0].ID)
	assert.Equal(t, "Which store does the task use?", made.Entries[0].Text)
	assert.Equal(t, []gateview.Field{{Label: "Proposal", Text: "Use the existing store."}}, made.Entries[0].Fields)
	assert.Equal(t, "DR-2", made.Entries[1].ID)
	assert.Equal(t, []gateview.Field{{Label: "Proposal", Text: "Decided: yes, keep it."}}, made.Entries[1].Fields)

	assumptions := group(t, view.More, "Assumptions")
	require.Len(t, assumptions.Entries, 2)
	assert.Equal(t, "A-1", assumptions.Entries[0].ID)
	assert.Equal(t, "The parser handles `a|b` tokens safely. (risk: low)", assumptions.Entries[0].Text)

	notPlanned := group(t, view.More, "Not planned")
	require.Len(t, notPlanned.Entries, 1)
	assert.Equal(t, "", notPlanned.Entries[0].ID)
	assert.Equal(t, "Sort the items: The task does not ask for it.", notPlanned.Entries[0].Text)

	assert.Empty(t, view.Warnings)
	assert.Equal(t, filepath.Join(dir, "plan.md"), view.Artifact)
}

func TestBuildFailed(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "failed-task")
	task, docs := loadFixture(t, dir)
	view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
		Kind: pipeline.ActionAsk, Phase: artifact.PhaseImplement, Gate: pipeline.GateFailed,
		Summary: "read implement.md", Reason: "implement has status failed and gate fail",
	}))

	assert.Equal(t, []string{"Commands that did not pass", "Deviations"}, titles(view.Needs))
	commands := group(t, view.Needs, "Commands that did not pass")
	require.Len(t, commands.Entries, 2)
	assert.Equal(t, "P-1", commands.Entries[0].ID)
	assert.Equal(t, "`go test ./internal/artifact`", commands.Entries[0].Text)
	assert.Equal(t, []gateview.Field{{Label: "Result", Text: "fail"}}, commands.Entries[0].Fields)
	assert.Equal(t, "Tests", commands.Entries[1].ID)
	assert.Equal(t, "`go test ./...`", commands.Entries[1].Text)
	assert.Equal(t, []gateview.Field{
		{Label: "Exit code", Text: "1"},
		{Label: "Result", Text: "failing test"},
	}, commands.Entries[1].Fields)

	deviations := group(t, view.Needs, "Deviations")
	require.Len(t, deviations.Entries, 1)
	assert.Equal(t, "DV-1", deviations.Entries[0].ID)
	assert.Equal(t, "The parser did not compile.", deviations.Entries[0].Text)
	assert.Equal(t, []gateview.Field{
		{Label: "Step", Text: "S-1"},
		{Label: "Needed", Text: "Fix the import in the parser."},
	}, deviations.Entries[0].Fields)

	assert.Equal(t, []string{"Summary", "Steps done"}, titles(view.More))
	steps := group(t, view.More, "Steps done")
	assert.Equal(t, "0 of 1", steps.Text)
	assert.False(t, steps.Agent)
	assert.Empty(t, view.Warnings)
	assert.Equal(t, filepath.Join(dir, "implement.md"), view.Artifact)
}

func TestBuildFailedKeepsReadableRows(t *testing.T) {
	const header = "---\ntask_id: task\nphase: implement\ndeviations: 0\n---\n\n" +
		"## Summary\n\nThe summary.\n\n## Deviations\n\nNone.\n\n"
	const phaseFail = "## Phase verification\n\n" +
		"| Phase | Command | Result |\n|-------|---------|--------|\n" +
		"| P-1 | `go test ./internal/artifact` | fail |\n\n"
	const gateFail = "## Gate\n\n" +
		"| Check | Command | Exit code | Result |\n|-------|---------|-----------|--------|\n" +
		"| Tests | `go test ./...` | 1 | failing test |\n"

	cases := []struct {
		name         string
		body         string
		problemTitle string
		problemText  string
		raw          string
		wantID       string
		wantText     string
		wantFields   []gateview.Field
	}{
		{
			name:         "gate without a table",
			body:         header + phaseFail + "## Gate\n\nNot run.\n",
			problemTitle: "Gate",
			problemText:  `implement.md: section "Gate": no table with the columns Check, Command, Exit code, Result`,
			raw:          "Not run.",
			wantID:       "P-1",
			wantText:     "`go test ./internal/artifact`",
			wantFields:   []gateview.Field{{Label: "Result", Text: "fail"}},
		},
		{
			name:         "gate section missing",
			body:         header + phaseFail,
			problemTitle: "Gate",
			problemText:  `implement.md has no section "Gate"`,
			wantID:       "P-1",
			wantText:     "`go test ./internal/artifact`",
			wantFields:   []gateview.Field{{Label: "Result", Text: "fail"}},
		},
		{
			name:         "phase verification without a table",
			body:         header + "## Phase verification\n\nNot run.\n\n" + gateFail,
			problemTitle: "Phase verification",
			problemText:  `implement.md: section "Phase verification": no table with the columns Phase, Command, Result`,
			raw:          "Not run.",
			wantID:       "Tests",
			wantText:     "`go test ./...`",
			wantFields: []gateview.Field{
				{Label: "Exit code", Text: "1"},
				{Label: "Result", Text: "failing test"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "implement.md", tc.body)
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)
			view := gateview.Build(gateview.Input{
				Dir: dir, Documents: docs,
				Action: pipeline.Action{
					Kind: pipeline.ActionAsk, Phase: artifact.PhaseImplement, Gate: pipeline.GateFailed,
					Summary: "read implement.md", Reason: "implement has status failed",
				},
			})

			assert.Equal(t, []string{tc.problemTitle, "Commands that did not pass"}, titles(view.Needs))
			problem := group(t, view.Needs, tc.problemTitle)
			assert.Equal(t, tc.problemText, problem.Problem)
			assert.Equal(t, tc.raw, problem.Raw)
			commands := group(t, view.Needs, "Commands that did not pass")
			require.Len(t, commands.Entries, 1)
			assert.Equal(t, tc.wantID, commands.Entries[0].ID)
			assert.Equal(t, tc.wantText, commands.Entries[0].Text)
			assert.Equal(t, tc.wantFields, commands.Entries[0].Fields)
		})
	}
}

func TestBuildQuestionsKeepsReadableSections(t *testing.T) {
	t.Run("open questions unreadable", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "ingest.md", "---\ntask_id: task\nphase: ingest\n"+
			"open_questions: 0\nblocking_questions: 0\nassumptions: 1\n---\n\n"+
			"## Summary\n\nThe ingest summary.\n\n"+
			"## Dependencies and blockers\n\n"+
			"| ID | Depends on | Status | Blocking |\n|----|------------|--------|----------|\n"+
			"| D-1 | Core task | done | yes |\n\n"+
			"## Assumptions\n\n"+
			"| ID | Assumption | Risk if wrong |\n|----|------------|---------------|\n"+
			"| A-1 | The schema does not change. | high |\n")
		writeFile(t, dir, "research.md", "---\ntask_id: task\nphase: research\n"+
			"blocking_questions: 0\ncontradicted_assumptions: 1\n---\n\n"+
			"## Summary\n\nThe research summary.\n\n"+
			"## Open questions\n\n"+
			"| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n"+
			"| RQ-1 | Which schema? | maybe | user |\n\n"+
			"## Assumptions check\n\n"+
			"| Ingest ID | Status | Evidence |\n|-----------|--------|----------|\n"+
			"| A-1 | contradicted | The schema changes in the current code. |\n")
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)
		view := gateview.Build(gateview.Input{
			Dir: dir, Documents: docs,
			Action: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseResearch, Gate: pipeline.GateQuestions,
				Summary: "answer the questions", Reason: "1 blocking questions",
			},
		})

		assert.Equal(t, []string{"Open questions", "Blocking dependencies", "Contradicted assumptions"}, titles(view.Needs))
		open := group(t, view.Needs, "Open questions")
		assert.Contains(t, open.Problem, `unknown value "maybe", want yes or no`)
		dependencies := group(t, view.Needs, "Blocking dependencies")
		require.Len(t, dependencies.Entries, 1)
		assert.Equal(t, "D-1", dependencies.Entries[0].ID)
		assert.Equal(t, "Core task", dependencies.Entries[0].Text)
		contradicted := group(t, view.Needs, "Contradicted assumptions")
		require.Len(t, contradicted.Entries, 1)
		assert.Equal(t, "A-1", contradicted.Entries[0].ID)
		assert.Equal(t, "The schema does not change.", contradicted.Entries[0].Text)
		assert.Equal(t, []gateview.Field{{Label: "Evidence", Text: "The schema changes in the current code."}}, contradicted.Entries[0].Fields)
		assert.Empty(t, view.Warnings)
	})

	t.Run("ingest assumptions unreadable", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "ingest.md", "---\ntask_id: task\nphase: ingest\n"+
			"open_questions: 0\nblocking_questions: 0\nassumptions: 0\n---\n\n"+
			"## Summary\n\nThe ingest summary.\n\n"+
			"## Dependencies and blockers\n\n"+
			"| ID | Depends on | Status | Blocking |\n|----|------------|--------|----------|\n"+
			"| D-1 | Core task | done | no |\n\n"+
			"## Assumptions\n\n"+
			"| ID | Assumption |\n|----|------------|\n"+
			"| A-1 | The schema does not change. |\n")
		writeFile(t, dir, "research.md", "---\ntask_id: task\nphase: research\n"+
			"blocking_questions: 0\ncontradicted_assumptions: 1\n---\n\n"+
			"## Summary\n\nThe research summary.\n\n"+
			"## Open questions\n\nNone.\n\n"+
			"## Assumptions check\n\n"+
			"| Ingest ID | Status | Evidence |\n|-----------|--------|----------|\n"+
			"| A-1 | contradicted | code |\n")
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)
		view := gateview.Build(gateview.Input{
			Dir: dir, Documents: docs,
			Action: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseResearch, Gate: pipeline.GateQuestions,
				Summary: "answer the questions", Reason: "1 contradicted assumptions",
			},
		})

		assert.Equal(t, []string{"Assumptions", "Contradicted assumptions"}, titles(view.Needs))
		assumptions := group(t, view.Needs, "Assumptions")
		assert.Equal(t, `ingest.md: section "Assumptions": no table with the columns ID, Assumption, Risk if wrong`, assumptions.Problem)
		assert.Equal(t, "| ID | Assumption |\n|----|------------|\n| A-1 | The schema does not change. |", assumptions.Raw)
		contradicted := group(t, view.Needs, "Contradicted assumptions")
		require.Len(t, contradicted.Entries, 1)
		assert.Equal(t, "A-1", contradicted.Entries[0].ID)
		assert.Empty(t, contradicted.Entries[0].Text)
		assert.Equal(t, []gateview.Field{{Label: "Evidence", Text: "code"}}, contradicted.Entries[0].Fields)
		assert.Empty(t, view.Warnings)
	})
}

func TestBuildNoGo(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "failed-task")
	task, docs := loadFixture(t, dir)

	for _, tc := range []struct {
		name  string
		gate  pipeline.GateKind
		phase artifact.Phase
	}{
		{name: "no go", gate: pipeline.GateNoGo, phase: artifact.PhasePlan},
		{name: "repeated no go", gate: pipeline.GateRepeatedNoGo, phase: artifact.PhaseVerify},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: tc.phase, Gate: tc.gate,
				Summary: "read the blockers", Reason: "verify gave NO_GO",
			}))

			assert.Equal(t, []string{"Blockers"}, titles(view.Needs))
			blockers := group(t, view.Needs, "Blockers")
			require.Len(t, blockers.Entries, 2)
			assert.Equal(t, "V-1", blockers.Entries[0].ID)
			assert.Equal(t, "The plan misses the import.", blockers.Entries[0].Text)
			assert.Equal(t, []gateview.Field{
				{Label: "Evidence", Text: "`plan.md:12`"},
				{Label: "Returns to", Text: "plan"},
			}, blockers.Entries[0].Fields)

			assert.Equal(t, []string{"Summary", "Criteria that are not met", "Notes"}, titles(view.More))
			criteria := group(t, view.More, "Criteria that are not met")
			require.Len(t, criteria.Entries, 2)
			assert.Equal(t, "AC-2", criteria.Entries[0].ID)
			assert.Equal(t, "partial: One case is missing.", criteria.Entries[0].Text)
			assert.Equal(t, "AC-3", criteria.Entries[1].ID)
			assert.Equal(t, "not met: The command does not exist.", criteria.Entries[1].Text)

			notes := group(t, view.More, "Notes")
			require.Len(t, notes.Entries, 1)
			assert.Equal(t, "V-3", notes.Entries[0].ID)
			assert.Equal(t, "Rename the helper.", notes.Entries[0].Text)

			assert.Empty(t, view.Warnings)
			assert.Equal(t, filepath.Join(dir, "verify.md"), view.Artifact)
		})
	}

	t.Run("retry", func(t *testing.T) {
		view := gateview.Retry(docs)

		assert.Empty(t, view.Needs)
		assert.Equal(t, []string{"Blockers"}, titles(view.More))
		blockers := group(t, view.More, "Blockers")
		require.Len(t, blockers.Entries, 2)
		assert.Equal(t, "V-1", blockers.Entries[0].ID)
		assert.Empty(t, view.Warnings)
		assert.Empty(t, view.Artifact)
	})
}

func TestBuildFinalReview(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "ran-task")
	task, docs := loadFixture(t, dir)
	commits := []gateview.Commit{
		{Hash: "aaaaaaa1111111", Subject: "one", Author: "agent", Verified: true},
		{Hash: "bbbbbbb2222222", Subject: "two", Author: "you", Verified: false},
	}
	action := pipeline.Action{
		Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GateFinalReview,
		Summary: "review the change", Reason: "verify gave GO",
	}

	t.Run("GO with one commit not verified", func(t *testing.T) {
		view := gateview.Build(gateview.Input{
			Dir: dir, Task: task, Action: action, Documents: docs, Commits: commits,
		})

		assert.Equal(t, []string{"Verdict", "Commits that are not verified"}, titles(view.Needs))
		verdict := group(t, view.Needs, "Verdict")
		assert.Equal(t, "GO", verdict.Text)
		assert.False(t, verdict.Agent)
		unverified := group(t, view.Needs, "Commits that are not verified")
		require.Len(t, unverified.Entries, 1)
		assert.Equal(t, "bbbbbbb", unverified.Entries[0].ID)
		assert.Equal(t, "two (you)", unverified.Entries[0].Text)

		assert.Equal(t, []string{"Summary", "Notes", "Acceptance criteria", "Branch and diff", "Commits"}, titles(view.More))
		criteria := group(t, view.More, "Acceptance criteria")
		require.Len(t, criteria.Entries, 2)
		assert.Equal(t, "AC-1", criteria.Entries[0].ID)
		assert.Equal(t, "met: The test passes.", criteria.Entries[0].Text)
		assert.Equal(t, "AC-2 (removed)", criteria.Entries[1].ID)
		assert.Equal(t, "gone", criteria.Entries[1].Text)

		branch := group(t, view.More, "Branch and diff")
		require.Len(t, branch.Entries, 2)
		assert.Equal(t, "", branch.Entries[0].ID)
		assert.Equal(t, "Branch: feat/ran-task", branch.Entries[0].Text)
		assert.Equal(t, "Diff: git diff a1b2c3d..feat/ran-task", branch.Entries[1].Text)

		all := group(t, view.More, "Commits")
		require.Len(t, all.Entries, 2)
		assert.Equal(t, "aaaaaaa", all.Entries[0].ID)
		assert.Equal(t, "agent, verified: one", all.Entries[0].Text)
		assert.Equal(t, "bbbbbbb", all.Entries[1].ID)
		assert.Equal(t, "you, not verified: two", all.Entries[1].Text)

		assert.Empty(t, view.Warnings)
		assert.Equal(t, filepath.Join(dir, "verify.md"), view.Artifact)
	})

	t.Run("SKIPPED", func(t *testing.T) {
		skipped := task
		skipped.Verify = &artifact.Verify{Verdict: artifact.VerdictSkipped}
		view := gateview.Build(gateview.Input{
			Dir: dir, Task: skipped, Action: action, Documents: docs, Commits: commits,
		})

		assert.Equal(t, []string{"Verdict", "Commits that are not verified"}, titles(view.Needs))
		assert.Equal(t, "SKIPPED", group(t, view.Needs, "Verdict").Text)
		assert.Equal(t, []string{"Summary", "Branch and diff", "Commits"}, titles(view.More))
		assert.Empty(t, view.Warnings)
	})

	t.Run("no verify.md", func(t *testing.T) {
		missing := task
		missing.Verify = nil
		emptyDir := t.TempDir()
		emptyDocs, err := artifact.ReadDocuments(emptyDir)
		require.NoError(t, err)
		view := gateview.Build(gateview.Input{
			Dir: emptyDir, Task: missing, Action: action, Documents: emptyDocs, Commits: commits,
		})

		assert.Equal(t, []string{"Verdict", "Commits that are not verified"}, titles(view.Needs))
		verdict := group(t, view.Needs, "Verdict")
		assert.Equal(t, "verify.md does not exist", verdict.Problem)
		assert.Equal(t, []string{"Branch and diff", "Commits"}, titles(view.More))
		assert.Empty(t, view.Warnings)
		assert.Equal(t, filepath.Join(emptyDir, "verify.md"), view.Artifact)
	})
}

func TestBuildPRGates(t *testing.T) {
	const headCommit = "f7a8b9c0123456789abcdef0123456789abcdef0"
	const prepared = "---\n" +
		"task_id: pr-task\n" +
		"phase: pr\n" +
		"version: 1\n" +
		"based_on_verify_version: 1\n" +
		"status: prepared\n" +
		"review: pending\n" +
		"approval:\n" +
		"head_commit: " + headCommit + "\n" +
		"base: main\n" +
		"head: feat/pr-task\n" +
		"state: draft\n" +
		"labels: []\n" +
		"reviewers: []\n" +
		"pr_url:\n" +
		"pr_number:" + "\n" +
		"failure:\n" +
		"---\n\n" +
		"# PR: Test\n\n" +
		"## Needs attention\n\n" +
		"| ID | Item | Needed |\n" +
		"|----|------|--------|\n" +
		"| NA-1 | Commit `f7a8b9c` does not follow the commit format. | Accept it. |\n\n" +
		"## Title\n\n" +
		"`feat: add thing (PROJ-123)`\n\n" +
		"## Description\n\n" +
		"The description.\n\n" +
		"## Changes\n\n" +
		"- One change.\n"

	prDir := func(t *testing.T) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "pr-task")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		return dir
	}

	t.Run("pr review", func(t *testing.T) {
		dir := prDir(t)
		writeFile(t, dir, "pr.md", prepared)
		task, docs := loadFixture(t, dir)
		view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GatePRReview,
			Summary: "review the pull request", Reason: "pr.md version 1 is prepared and waits for your approval",
		}))

		assert.Equal(t, []string{"Needs attention"}, titles(view.Needs))
		needs := group(t, view.Needs, "Needs attention")
		require.Len(t, needs.Entries, 1)
		assert.Equal(t, "NA-1", needs.Entries[0].ID)
		assert.Equal(t, "Commit `f7a8b9c` does not follow the commit format.", needs.Entries[0].Text)
		assert.Equal(t, []gateview.Field{{Label: "Needed", Text: "Accept it."}}, needs.Entries[0].Fields)

		assert.Equal(t, []string{"Pull request", "Title", "Description"}, titles(view.More))
		pr := group(t, view.More, "Pull request")
		require.Len(t, pr.Entries, 1)
		assert.Equal(t, []gateview.Field{
			{Label: "Base", Text: "main"},
			{Label: "Head", Text: "feat/pr-task"},
			{Label: "Commit", Text: headCommit},
			{Label: "State", Text: "draft"},
			{Label: "Labels", Text: "none"},
			{Label: "Reviewers", Text: "none"},
		}, pr.Entries[0].Fields)
		assert.Equal(t, "feat: add thing (PROJ-123)", group(t, view.More, "Title").Text)
		assert.Equal(t, "The description.\n\n## Changes\n\n- One change.", group(t, view.More, "Description").Text)
		assert.Equal(t, filepath.Join(dir, "pr.md"), view.Artifact)
		assert.Empty(t, view.Warnings)
	})

	t.Run("open failed", func(t *testing.T) {
		failed := strings.Replace(prepared, "status: prepared", "status: failed", 1)
		failed = strings.Replace(failed, "review: pending", "review: approved", 1)
		failed = strings.Replace(failed, "failure:", `failure: "the push failed"`, 1)
		dir := prDir(t)
		writeFile(t, dir, "pr.md", failed)
		task, docs := loadFixture(t, dir)
		view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GateOpenFailed,
			Summary: "read the failure, then try again or give feedback", Reason: "the pull request is not open: the push failed",
		}))

		assert.Equal(t, []string{"Failure", "Needs attention"}, titles(view.Needs))
		assert.Equal(t, "the push failed", group(t, view.Needs, "Failure").Text)
		assert.Equal(t, []string{"Pull request", "Title", "Description"}, titles(view.More))
		assert.Equal(t, filepath.Join(dir, "pr.md"), view.Artifact)
	})

	t.Run("old pr failed", func(t *testing.T) {
		dir := prDir(t)
		writeFile(t, dir, "pr.md", "---\n"+
			"task_id: pr-task\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: failed\n---\n")
		task, docs := loadFixture(t, dir)
		view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GatePRFailed,
			Summary: "read pr.md, correct the problem, then run pear-pr", Reason: "pr.md has status failed",
		}))

		assert.Equal(t, []string{"Needs attention"}, titles(view.Needs))
		assert.Equal(t, `pr.md has no section "Needs attention"`, group(t, view.Needs, "Needs attention").Problem)
		assert.Empty(t, view.More)
		assert.Equal(t, filepath.Join(dir, "pr.md"), view.Artifact)
	})
}

func TestBuildKeepsUnreadableSection(t *testing.T) {
	t.Run("not planned of failed-task", func(t *testing.T) {
		dir := filepath.Join("..", "artifact", "testdata", "failed-task")
		task, docs := loadFixture(t, dir)
		view := gateview.Build(Input(t, dir, task, docs, pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan, Gate: pipeline.GatePlanReview,
			Summary: "review plan.md", Reason: "plan.md version 1 waits for approval",
		}))

		groups := append(append([]gateview.Group{}, view.Needs...), view.More...)
		count := 0
		for _, g := range groups {
			if g.Title == "Not planned" {
				count++
			}
		}
		assert.Equal(t, 1, count)
		notPlanned := group(t, view.More, "Not planned")
		assert.Equal(t, `plan.md: section "Not planned": row "x" has 3 cells, want 2`, notPlanned.Problem)
		assert.Equal(t, "| Item | Reason |\n|------|--------|\n| x | y | z |", notPlanned.Raw)
		assert.Contains(t, view.Warnings, `plan.md: field "steps" is 2, but the section "Phases and steps" has 1`)
	})

	t.Run("findings with an unknown severity", func(t *testing.T) {
		dir := t.TempDir()
		content := "---\ntask_id: task\nphase: verify\n---\n\n" +
			"## Summary\n\nThe summary.\n\n" +
			"## Acceptance criteria\n\n| AC | Verdict | Notes |\n|----|---------|-------|\n| AC-1 | met | OK |\n\n" +
			"## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n" +
			"|----|----------|---------|----------|------------|\n" +
			"| V-1 | minor | Find it. | log | plan |\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "verify.md"), []byte(content), 0o644))
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)

		view := gateview.Build(gateview.Input{
			Dir: dir, Task: artifact.Task{}, Documents: docs, Commits: nil,
			Action: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan, Gate: pipeline.GateNoGo,
				Summary: "read the blockers", Reason: "verify gave NO_GO",
			},
		})

		groups := append(append([]gateview.Group{}, view.Needs...), view.More...)
		count := 0
		var findings gateview.Group
		for _, g := range groups {
			if g.Title == "Findings" {
				count++
				findings = g
			}
		}
		assert.Equal(t, 1, count)
		assert.Contains(t, findings.Problem, `unknown value "minor", want blocker or note`)
		assert.Equal(t, []string{"Findings"}, titles(view.Needs))
		for _, g := range view.More {
			assert.NotEqual(t, "Notes", g.Title)
		}
		assert.Empty(t, view.Warnings)
	})
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func Input(t *testing.T, dir string, task artifact.Task, docs artifact.Documents, action pipeline.Action) gateview.Input {
	t.Helper()

	return gateview.Input{Dir: dir, Task: task, Action: action, Documents: docs}
}

func loadFixture(t *testing.T, dir string) (artifact.Task, artifact.Documents) {
	t.Helper()

	task, err := artifact.Load(dir)
	require.NoError(t, err)
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	return task, docs
}

func titles(groups []gateview.Group) []string {
	result := make([]string, 0, len(groups))
	for _, g := range groups {
		result = append(result, g.Title)
	}
	return result
}

func group(t *testing.T, groups []gateview.Group, title string) gateview.Group {
	t.Helper()

	for _, g := range groups {
		if g.Title == title {
			return g
		}
	}
	t.Fatalf("group %q not found in %s", title, strings.Join(titles(groups), ", "))
	return gateview.Group{}
}

func TestBuildNamesEntries(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		action  pipeline.Action
		commits []gateview.Commit
		group   string
		noun    string
	}{
		{
			name: "open decisions", fixture: "ran-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan, Gate: pipeline.GatePlanReview},
			group:  "Open decisions", noun: "decision",
		},
		{
			name: "blocking questions", fixture: "failed-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhaseIngest, Gate: pipeline.GateQuestions},
			group:  "Blocking questions", noun: "question",
		},
		{
			name: "blocking dependencies", fixture: "failed-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhaseIngest, Gate: pipeline.GateQuestions},
			group:  "Blocking dependencies", noun: "",
		},
		{
			name: "contradicted assumptions", fixture: "failed-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhaseResearch, Gate: pipeline.GateQuestions},
			group:  "Contradicted assumptions", noun: "contradicted assumption",
		},
		{
			name: "failed commands", fixture: "failed-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhaseImplement, Gate: pipeline.GateFailed},
			group:  "Commands that did not pass", noun: "failed command",
		},
		{
			name: "deviations", fixture: "failed-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhaseImplement, Gate: pipeline.GateFailed},
			group:  "Deviations", noun: "deviation",
		},
		{
			name: "blockers", fixture: "failed-task",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan, Gate: pipeline.GateNoGo},
			group:  "Blockers", noun: "blocker",
		},
		{
			name: "unverified commits", fixture: "ran-task",
			action:  pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GateFinalReview},
			commits: []gateview.Commit{{Hash: "bbbbbbb2222222", Subject: "two", Author: gateview.AuthorYou}},
			group:   "Commits that are not verified", noun: "unverified commit",
		},
		{
			name: "verdict has no noun", fixture: "ran-task",
			action:  pipeline.Action{Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GateFinalReview},
			commits: []gateview.Commit{{Hash: "bbbbbbb2222222", Subject: "two", Author: gateview.AuthorYou}},
			group:   "Verdict", noun: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join("..", "artifact", "testdata", tc.fixture)
			task, docs := loadFixture(t, dir)
			view := gateview.Build(gateview.Input{
				Dir: dir, Task: task, Action: tc.action, Documents: docs, Commits: tc.commits,
			})
			g := group(t, view.Needs, tc.group)
			assert.Equal(t, tc.noun, g.Noun)
		})
	}
}
