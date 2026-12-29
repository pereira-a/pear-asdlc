package gateview_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func TestShowFitsEachPhase(t *testing.T) {
	cases := []struct {
		name         string
		fixture      string
		phase        artifact.Phase
		resultFields []string
		wantNeeds    []string
		wantMore     []string
	}{
		{
			name:    "ingest",
			fixture: "finished-task",
			phase:   artifact.PhaseIngest,
			resultFields: []string{
				"version", "status", "gate", "open_questions",
				"blocking_questions", "assumptions",
			},
			wantNeeds: []string{"Blocking questions", "Blocking dependencies"},
			wantMore:  []string{"Summary", "Acceptance criteria", "Assumptions"},
		},
		{
			name:    "research",
			fixture: "failed-task",
			phase:   artifact.PhaseResearch,
			resultFields: []string{
				"version", "status", "gate", "blocking_questions",
				"contradicted_assumptions",
			},
			wantNeeds: []string{"Blocking questions", "Blocking dependencies", "Contradicted assumptions"},
			wantMore:  []string{"Summary", "Constraints", "Risks"},
		},
		{
			name:    "plan",
			fixture: "finished-task",
			phase:   artifact.PhasePlan,
			resultFields: []string{
				"version", "status", "review", "decisions_for_review",
				"phases", "steps",
			},
			wantNeeds: []string{"Open decisions"},
			wantMore:  []string{"Summary", "Approach", "Phases", "Assumptions"},
		},
		{
			name:    "implement",
			fixture: "finished-task",
			phase:   artifact.PhaseImplement,
			resultFields: []string{
				"version", "status", "gate", "steps_done", "steps_total",
				"deviations", "branch", "commits",
			},
			wantNeeds: []string{},
			wantMore:  []string{"Summary", "Steps done", "Gate"},
		},
		{
			name:    "verify",
			fixture: "finished-task",
			phase:   artifact.PhaseVerify,
			resultFields: []string{
				"version", "status", "verdict", "returns_to", "blockers",
				"notes", "no_go_count", "verified_commit", "skipped_by", "skip_reason",
			},
			wantNeeds: []string{},
			wantMore:  []string{"Summary", "Acceptance criteria", "Notes", "Gate (re-run)"},
		},
		{
			name:    "pr",
			fixture: "finished-task",
			phase:   artifact.PhasePR,
			resultFields: []string{
				"version", "status", "pr_url", "pr_number", "state", "base", "head",
			},
			wantNeeds: []string{},
			wantMore:  []string{"Title", "Description"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join("..", "artifact", "testdata", tc.fixture)
			task, docs := loadFixture(t, dir)
			view := gateview.Show(gateview.Input{Dir: dir, Task: task, Documents: docs},
				pipeline.PhaseStatus{Phase: tc.phase, Version: 1, State: pipeline.StateBlocked})

			result := group(t, view.Fields, "Result")
			require.Len(t, result.Entries, 1)
			var gotFields []string
			for _, field := range result.Entries[0].Fields {
				gotFields = append(gotFields, field.Label)
			}
			assert.Equal(t, tc.resultFields, gotFields)
			assert.Equal(t, tc.wantNeeds, titles(view.Needs))
			assert.Equal(t, tc.wantMore, titles(view.More))
			assert.Equal(t, filepath.Join(dir, string(tc.phase)+".md"), view.Artifact)
			assert.Equal(t, string(tc.phase)+": blocked", view.Title)
		})
	}

	t.Run("pr description with headings", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "pr.md", "---\n"+
			"task_id: task\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: complete\n"+
			"pr_url: https://example.com/pr/1\n"+
			"---\n\n"+
			"## Title\n\n`feat: thing`\n\n"+
			"## Description (as submitted)\n\nThe intro.\n\n"+
			"## Summary\n\nThe summary text.\n\n"+
			"## Changes\n\nThe changes text.\n\n"+
			"## Changelog\n\n| Version | Change |\n|---------|--------|\n| 1 | Initial |\n")
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)

		view := gateview.Show(gateview.Input{Dir: dir, Documents: docs},
			pipeline.PhaseStatus{Phase: artifact.PhasePR, State: pipeline.StateBlocked})

		description := group(t, view.More, "Description")
		assert.Contains(t, description.Text, "The intro.")
		assert.Contains(t, description.Text, "## Summary")
		assert.Contains(t, description.Text, "The summary text.")
		assert.Contains(t, description.Text, "## Changes")
		assert.Contains(t, description.Text, "The changes text.")
		assert.NotContains(t, description.Text, "Initial")
	})

	t.Run("done state moves needs to more", func(t *testing.T) {
		dir := filepath.Join("..", "artifact", "testdata", "finished-task")
		task, docs := loadFixture(t, dir)
		view := gateview.Show(gateview.Input{Dir: dir, Task: task, Documents: docs},
			pipeline.PhaseStatus{Phase: artifact.PhaseIngest, State: pipeline.StateDone})

		assert.Empty(t, view.Needs)
		require.NotEmpty(t, view.More)
		assert.Equal(t, "Blocking questions", view.More[0].Title)
		assert.Equal(t, "Blocking dependencies", view.More[1].Title)
		assert.Equal(t, []string{
			"Blocking questions", "Blocking dependencies", "Summary",
			"Acceptance criteria", "Assumptions",
		}, titles(view.More))
	})
}

func TestShowGivesReasonWhenOutOfDate(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "finished-task")
	task, docs := loadFixture(t, dir)
	reason := "implement.md is based on plan version 1, but plan.md is at version 2"

	t.Run("out of date", func(t *testing.T) {
		view := gateview.Show(gateview.Input{Dir: dir, Task: task, Documents: docs},
			pipeline.PhaseStatus{
				Phase: artifact.PhaseImplement, Version: 1,
				State: pipeline.StateOutOfDate, Reason: reason,
			})

		require.NotEmpty(t, view.Warnings)
		assert.Equal(t, "implement is out of date: "+reason, view.Warnings[0])
	})

	t.Run("done", func(t *testing.T) {
		view := gateview.Show(gateview.Input{Dir: dir, Task: task, Documents: docs},
			pipeline.PhaseStatus{Phase: artifact.PhaseImplement, Version: 1, State: pipeline.StateDone})

		for _, warning := range view.Warnings {
			assert.NotContains(t, warning, "is out of date")
		}
	})
}

func TestFullHasEverySection(t *testing.T) {
	dir := filepath.Join("..", "artifact", "testdata", "finished-task")
	task, docs := loadFixture(t, dir)
	phases := []artifact.Phase{
		artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan,
		artifact.PhaseImplement, artifact.PhaseVerify, artifact.PhasePR,
	}

	for _, phase := range phases {
		t.Run(string(phase), func(t *testing.T) {
			view := gateview.Full(gateview.Input{Dir: dir, Task: task, Documents: docs},
				pipeline.PhaseStatus{Phase: phase, Version: 1, State: pipeline.StateDone})

			var want []string
			for _, section := range docs[phase].Sections() {
				if section.Heading == "" {
					want = append(want, "Text")
					continue
				}
				want = append(want, section.Heading)
			}
			assert.Equal(t, want, titles(view.More))
			assert.Equal(t, string(phase)+": done", view.Title)
			assert.Equal(t, filepath.Join(dir, string(phase)+".md"), view.Artifact)
		})
	}
}
