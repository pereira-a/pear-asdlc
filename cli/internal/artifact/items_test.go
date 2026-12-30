package artifact_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestItemsReadsTemplates(t *testing.T) {
	type sectionCase struct {
		heading string
		ids     []string
	}
	cases := []struct {
		skill    string
		file     string
		phase    artifact.Phase
		sections []sectionCase
	}{
		{
			skill: "pear-ingest", file: "ingest.md", phase: artifact.PhaseIngest,
			sections: []sectionCase{
				{heading: "Dependencies and blockers", ids: []string{"D-1"}},
				{heading: "Open questions", ids: []string{"Q-1"}},
				{heading: "Assumptions", ids: []string{"A-1"}},
			},
		},
		{
			skill: "pear-research", file: "research.md", phase: artifact.PhaseResearch,
			sections: []sectionCase{
				{heading: "Open questions", ids: []string{"RQ-1"}},
				{heading: "Assumptions check", ids: []string{"A-1"}},
			},
		},
		{
			skill: "pear-plan", file: "plan.md", phase: artifact.PhasePlan,
			sections: []sectionCase{
				{heading: "Decisions for review", ids: []string{"DR-1"}},
				{heading: "Phases and steps", ids: []string{"P-1", "P-2"}},
				{heading: "Not planned", ids: nil},
			},
		},
		{
			skill: "pear-implement", file: "implement.md", phase: artifact.PhaseImplement,
			sections: []sectionCase{
				{heading: "Phase verification", ids: []string{"P-1"}},
				{heading: "Gate", ids: []string{"Format", "Lint", "Tests"}},
				{heading: "Deviations", ids: nil},
			},
		},
		{
			skill: "pear-verify", file: "verify.md", phase: artifact.PhaseVerify,
			sections: []sectionCase{
				{heading: "Acceptance criteria", ids: []string{"AC-1"}},
				{heading: "Findings", ids: []string{"V-1"}},
			},
		},
		{
			skill: "pear-pr", file: "pr.md", phase: artifact.PhasePR,
			sections: []sectionCase{
				{heading: "Needs attention", ids: []string{"NA-1"}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join("..", "..", "..", "skills", tc.skill, "assets", tc.file)
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			content := strings.ReplaceAll(string(data), "yes / no", "yes")
			content = strings.ReplaceAll(content, "confirmed / contradicted / unverified", "confirmed")

			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, tc.file), []byte(content), 0o644))
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)
			doc := docs[tc.phase]
			require.NotNil(t, doc)

			for _, section := range tc.sections {
				s := doc.Items(section.heading)
				assert.Empty(t, s.Problem, section.heading)
				var ids []string
				for _, item := range s.Items {
					ids = append(ids, item.ID)
				}
				assert.Equal(t, section.ids, ids, section.heading)
			}
		})
	}
}

func TestItemsReadsRanTask(t *testing.T) {
	docs, err := artifact.ReadDocuments(filepath.Join("testdata", "ran-task"))
	require.NoError(t, err)

	t.Run("ingest questions", func(t *testing.T) {
		s := docs[artifact.PhaseIngest].Items("Open questions")
		require.Empty(t, s.Problem)
		require.Len(t, s.Items, 2)
		q1, q2 := s.Items[0], s.Items[1]
		assert.Equal(t, "Q-1", q1.ID)
		value, remark := q1.Value("Blocking")
		assert.Equal(t, "no", value)
		assert.Equal(t, "resolved", remark)
		assert.True(t, q1.Resolved())
		assert.Equal(t, "Does the old API stay?", q1.Fields["Question"])
		assert.Equal(t, "Q-2", q2.ID)
		assert.Equal(t, "no", q2.Fields["Blocking"])
		assert.False(t, q2.Resolved())
	})

	t.Run("ingest dependencies", func(t *testing.T) {
		s := docs[artifact.PhaseIngest].Items("Dependencies and blockers")
		require.Empty(t, s.Problem)
		require.Len(t, s.Items, 1)
		value, remark := s.Items[0].Value("Blocking")
		assert.Equal(t, "no", value)
		assert.Equal(t, "see A-1", remark)
	})

	t.Run("ingest assumptions", func(t *testing.T) {
		s := docs[artifact.PhaseIngest].Items("Assumptions")
		require.Empty(t, s.Problem)
		require.Len(t, s.Items, 2)
		assert.Equal(t, "A-1", s.Items[0].ID)
		assert.Contains(t, s.Items[0].Fields["Assumption"], "`a|b`")
		assert.Greater(t, len(s.Items[1].Fields["Assumption"]), 400)
	})

	t.Run("research", func(t *testing.T) {
		open := docs[artifact.PhaseResearch].Items("Open questions")
		require.Empty(t, open.Problem)
		assert.Empty(t, open.Items)

		check := docs[artifact.PhaseResearch].Items("Assumptions check")
		require.Empty(t, check.Problem)
		require.Len(t, check.Items, 2)
		first, _ := check.Items[0].Value("Status")
		second, _ := check.Items[1].Value("Status")
		assert.Equal(t, "confirmed", first)
		assert.Equal(t, "contradicted", second)
	})

	t.Run("plan decisions", func(t *testing.T) {
		s := docs[artifact.PhasePlan].Items("Decisions for review")
		require.Empty(t, s.Problem)
		require.Len(t, s.Items, 3)
		assert.Equal(t, "DR-1", s.Items[0].ID)
		assert.Equal(t, "decided", s.Items[0].Remark)
		assert.True(t, s.Items[0].Decided())
		assert.Equal(t, "DR-2", s.Items[1].ID)
		assert.True(t, s.Items[1].Decided())
		assert.Equal(t, "DR-3", s.Items[2].ID)
		assert.False(t, s.Items[2].Decided())
		assert.Equal(t, "Plain text.", s.Items[2].Fields["Proposal"])
	})

	t.Run("plan phases", func(t *testing.T) {
		s := docs[artifact.PhasePlan].Items("Phases and steps")
		require.Empty(t, s.Problem)
		require.Len(t, s.Items, 3)
		assert.Equal(t, "P-2", s.Items[0].ID)
		assert.Equal(t, "Draw the view", s.Items[0].Fields["Goal"])
		require.Len(t, s.Items[0].Items, 2)
		assert.Equal(t, "S-2", s.Items[0].Items[0].ID)
		assert.Equal(t, "P-1", s.Items[1].ID)
		require.Len(t, s.Items[1].Items, 2)
		assert.Equal(t, "P-3", s.Items[2].ID)
		assert.Equal(t, "v2", s.Items[2].Remark)
		assert.Equal(t, "Write the documentation", s.Items[2].Fields["Goal"])
		require.Len(t, s.Items[2].Items, 1)
		assert.Equal(t, "S-5", s.Items[2].Items[0].ID)
	})

	t.Run("plan not planned", func(t *testing.T) {
		s := docs[artifact.PhasePlan].Items("Not planned")
		require.Empty(t, s.Problem)
		require.Len(t, s.Items, 1)
		assert.Equal(t, "Sort the items", s.Items[0].ID)
		assert.Equal(t, "The task does not ask for it.", s.Items[0].Fields["Reason"])
	})

	t.Run("implement", func(t *testing.T) {
		phases := docs[artifact.PhaseImplement].Items("Phase verification")
		require.Empty(t, phases.Problem)
		require.Len(t, phases.Items, 1)
		value, remark := phases.Items[0].Value("Result")
		assert.Equal(t, "pass", value)
		assert.Equal(t, "7 files", remark)

		gate := docs[artifact.PhaseImplement].Items("Gate")
		require.Empty(t, gate.Problem)
		require.Len(t, gate.Items, 3)
		assert.Equal(t, "0", gate.Items[0].Fields["Exit code"])

		deviations := docs[artifact.PhaseImplement].Items("Deviations")
		require.Empty(t, deviations.Problem)
		assert.Empty(t, deviations.Items)
	})

	t.Run("verify", func(t *testing.T) {
		criteria := docs[artifact.PhaseVerify].Items("Acceptance criteria")
		require.Empty(t, criteria.Problem)
		require.Len(t, criteria.Items, 2)
		assert.Equal(t, "AC-1", criteria.Items[0].ID)
		assert.Equal(t, "met", criteria.Items[0].Fields["Verdict"])
		assert.Equal(t, "AC-2", criteria.Items[1].ID)
		assert.Equal(t, "removed", criteria.Items[1].Remark)
		assert.Equal(t, "gone", criteria.Items[1].Fields["Verdict"])

		findings := docs[artifact.PhaseVerify].Items("Findings")
		require.Empty(t, findings.Problem)
		require.Len(t, findings.Items, 1)
		value, remark := findings.Items[0].Value("Severity")
		assert.Equal(t, "note", value)
		assert.Equal(t, "was blocker", remark)
	})

	t.Run("no count text", func(t *testing.T) {
		sections := map[artifact.Phase][]string{
			artifact.PhaseIngest:    {"Dependencies and blockers", "Open questions", "Assumptions"},
			artifact.PhaseResearch:  {"Open questions", "Assumptions check"},
			artifact.PhasePlan:      {"Decisions for review", "Phases and steps", "Not planned"},
			artifact.PhaseImplement: {"Phase verification", "Gate", "Deviations"},
			artifact.PhaseVerify:    {"Acceptance criteria", "Findings"},
		}
		for phase, headings := range sections {
			for _, heading := range headings {
				s := docs[phase].Items(heading)
				assert.Empty(t, docs[phase].CheckCounts(s), "%s %s", phase, heading)
			}
		}
	})
}

func TestItemsReportsProblem(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		phase   artifact.Phase
		body    string
		heading string
		problem string
		raw     string
	}{
		{
			name: "no file", file: "plan.md", phase: artifact.PhaseVerify, heading: "Findings",
			problem: "verify.md does not exist",
		},
		{
			name: "no heading", file: "plan.md", phase: artifact.PhasePlan,
			body: "## Summary\n\nThe summary.\n", heading: "Not planned",
			problem: `plan.md has no section "Not planned"`,
		},
		{
			name: "no contract table", file: "plan.md", phase: artifact.PhasePlan,
			body: "## Not planned\n\nSome text.\n", heading: "Not planned",
			problem: `plan.md: section "Not planned": no table with the columns Item, Reason`,
			raw:     "Some text.",
		},
		{
			name: "different number of cells", file: "plan.md", phase: artifact.PhasePlan,
			body:    "## Not planned\n\n| Item | Reason |\n|------|--------|\n| x | y | z |\n",
			heading: "Not planned",
			problem: `plan.md: section "Not planned": row "x" has 3 cells, want 2`,
			raw:     "| Item | Reason |\n|------|--------|\n| x | y | z |",
		},
		{
			name: "missing cell", file: "plan.md", phase: artifact.PhasePlan,
			body:    "## Not planned\n\n| Item | Reason |\n|------|--------|\n| x |\n",
			heading: "Not planned",
			problem: `plan.md: section "Not planned": row "x" has 1 cells, want 2`,
			raw:     "| Item | Reason |\n|------|--------|\n| x |",
		},
		{
			name: "text directly below the table", file: "plan.md", phase: artifact.PhasePlan,
			body:    "## Not planned\n\n| Item | Reason |\n|------|--------|\n| x | y |\nMore text\n",
			heading: "Not planned",
			problem: `plan.md: section "Not planned": row "More text" has 1 cells, want 2`,
			raw:     "| Item | Reason |\n|------|--------|\n| x | y |\nMore text",
		},
		{
			name: "unknown value", file: "verify.md", phase: artifact.PhaseVerify,
			body:    "## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|---------|----------|------------|\n| V-1 | minor | Find it. | log | plan |\n",
			heading: "Findings",
			problem: `verify.md: section "Findings": row "V-1": column "Severity": unknown value "minor", want blocker or note`,
			raw:     "| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|---------|----------|------------|\n| V-1 | minor | Find it. | log | plan |",
		},
		{
			name: "phase heading with a wrong format", file: "plan.md", phase: artifact.PhasePlan,
			body: "## Phases and steps\n\n### P-1 goal\n", heading: "Phases and steps",
			problem: `plan.md: section "Phases and steps": heading "P-1 goal", want "P-<number>: <goal>"`,
			raw:     "### P-1 goal",
		},
		{
			name: "phase without a step table", file: "plan.md", phase: artifact.PhasePlan,
			body: "## Phases and steps\n\n### P-1: Do it\n\nText.\n", heading: "Phases and steps",
			problem: `plan.md: section "Phases and steps": P-1 has no table with the columns Step, Instruction`,
			raw:     "### P-1: Do it\n\nText.",
		},
		{
			name: "phases without a heading", file: "plan.md", phase: artifact.PhasePlan,
			body: "## Phases and steps\n\nSome text.\n", heading: "Phases and steps",
			problem: `plan.md: section "Phases and steps": no heading, want "### P-<number>: <goal>"`,
			raw:     "Some text.",
		},
		{
			name: "phase heading of level 4", file: "plan.md", phase: artifact.PhasePlan,
			body:    "## Phases and steps\n\n#### P-1: goal\n\n| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |\n",
			heading: "Phases and steps",
			problem: `plan.md: section "Phases and steps": no heading, want "### P-<number>: <goal>"`,
			raw:     "#### P-1: goal\n\n| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |",
		},
		{
			name: "steps without a phase heading", file: "plan.md", phase: artifact.PhasePlan,
			body:    "## Phases and steps\n\n| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |\n",
			heading: "Phases and steps",
			problem: `plan.md: section "Phases and steps": no heading, want "### P-<number>: <goal>"`,
			raw:     "| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.body != "" {
				content := "---\ntask_id: task\nphase: " + string(tc.phase) + "\n---\n\n" + tc.body
				require.NoError(t, os.WriteFile(filepath.Join(dir, tc.file), []byte(content), 0o644))
			}
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)
			s := docs[tc.phase].Items(tc.heading)
			if tc.problem == "" {
				assert.NoError(t, s.Problem)
			} else {
				require.Error(t, s.Problem)
				assert.Equal(t, tc.problem, s.Problem.Error())
			}
			assert.Equal(t, tc.raw, s.Raw)
		})
	}
}

func TestCheckCounts(t *testing.T) {
	cases := []struct {
		name     string
		file     string
		phase    artifact.Phase
		front    string
		body     string
		heading  string
		problem  bool
		expected []string
	}{
		{
			name: "open questions", file: "ingest.md", phase: artifact.PhaseIngest,
			front:    "open_questions: 0\nblocking_questions: 0\n",
			body:     "## Open questions\n\n| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| Q-1 | Why? | no | PO |\n",
			heading:  "Open questions",
			expected: []string{`ingest.md: field "open_questions" is 0, but the section "Open questions" has 1`},
		},
		{
			name: "blocking questions ingest", file: "ingest.md", phase: artifact.PhaseIngest,
			front:    "open_questions: 1\nblocking_questions: 0\n",
			body:     "## Open questions\n\n| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| Q-1 | Why? | yes | PO |\n",
			heading:  "Open questions",
			expected: []string{`ingest.md: field "blocking_questions" is 0, but the section "Open questions" has 1`},
		},
		{
			name: "blocking questions research", file: "research.md", phase: artifact.PhaseResearch,
			front:    "blocking_questions: 0\n",
			body:     "## Open questions\n\n| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| RQ-1 | Why? | yes | user |\n",
			heading:  "Open questions",
			expected: []string{`research.md: field "blocking_questions" is 0, but the section "Open questions" has 1`},
		},
		{
			name: "assumptions", file: "ingest.md", phase: artifact.PhaseIngest,
			front:    "assumptions: 2\n",
			body:     "## Assumptions\n\n| ID | Assumption | Risk if wrong |\n|----|------------|---------------|\n| A-1 | One. | low |\n",
			heading:  "Assumptions",
			expected: []string{`ingest.md: field "assumptions" is 2, but the section "Assumptions" has 1`},
		},
		{
			name: "contradicted assumptions", file: "research.md", phase: artifact.PhaseResearch,
			front:    "contradicted_assumptions: 0\n",
			body:     "## Assumptions check\n\n| Ingest ID | Status | Evidence |\n|-----------|--------|----------|\n| A-1 | contradicted | log |\n",
			heading:  "Assumptions check",
			expected: []string{`research.md: field "contradicted_assumptions" is 0, but the section "Assumptions check" has 1`},
		},
		{
			name: "decisions for review", file: "plan.md", phase: artifact.PhasePlan,
			front:    "decisions_for_review: 2\n",
			body:     "## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n|----|----------|----------|--------|\n| DR-1 (decided) | A? | Yes. | Fine. |\n| DR-2 | B? | No. | Fine. |\n",
			heading:  "Decisions for review",
			expected: []string{`plan.md: field "decisions_for_review" is 2, but the section "Decisions for review" has 1`},
		},
		{
			name: "phases", file: "plan.md", phase: artifact.PhasePlan,
			front:    "phases: 2\nsteps: 1\n",
			body:     "## Phases and steps\n\n### P-1: One\n\n| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |\n",
			heading:  "Phases and steps",
			expected: []string{`plan.md: field "phases" is 2, but the section "Phases and steps" has 1`},
		},
		{
			name: "steps", file: "plan.md", phase: artifact.PhasePlan,
			front:    "phases: 1\nsteps: 1\n",
			body:     "## Phases and steps\n\n### P-1: One\n\n| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |\n| S-2 | Do more. |\n",
			heading:  "Phases and steps",
			expected: []string{`plan.md: field "steps" is 1, but the section "Phases and steps" has 2`},
		},
		{
			name: "deviations", file: "implement.md", phase: artifact.PhaseImplement,
			front:    "deviations: 0\n",
			body:     "## Deviations\n\n| ID | Step | What happened | Needed |\n|----|------|---------------|--------|\n| DV-1 | S-1 | It broke. | Fix it. |\n",
			heading:  "Deviations",
			expected: []string{`implement.md: field "deviations" is 0, but the section "Deviations" has 1`},
		},
		{
			name: "blockers", file: "verify.md", phase: artifact.PhaseVerify,
			front:    "blockers: 0\nnotes: 1\n",
			body:     "## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|---------|----------|------------|\n| V-1 | blocker | Find it. | log | plan |\n| V-2 | note | Rename it. | log | plan |\n",
			heading:  "Findings",
			expected: []string{`verify.md: field "blockers" is 0, but the section "Findings" has 1`},
		},
		{
			name: "notes", file: "verify.md", phase: artifact.PhaseVerify,
			front:    "blockers: 0\nnotes: 0\n",
			body:     "## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|---------|----------|------------|\n| V-1 | note | Rename it. | log | plan |\n",
			heading:  "Findings",
			expected: []string{`verify.md: field "notes" is 0, but the section "Findings" has 1`},
		},
		{
			name: "missing field", file: "plan.md", phase: artifact.PhasePlan,
			front:    "phases: 1\n",
			body:     "## Phases and steps\n\n### P-1: One\n\n| Step | Instruction |\n|------|-------------|\n| S-1 | Do it. |\n",
			heading:  "Phases and steps",
			expected: []string{`plan.md: field "steps": missing value`},
		},
		{
			name: "section with a problem", file: "plan.md", phase: artifact.PhasePlan,
			front:    "phases: 1\nsteps: 99\n",
			body:     "## Phases and steps\n\n### P-1 bad\n",
			heading:  "Phases and steps",
			problem:  true,
			expected: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			content := "---\ntask_id: task\nphase: " + string(tc.phase) + "\n" + tc.front + "---\n\n" + tc.body
			require.NoError(t, os.WriteFile(filepath.Join(dir, tc.file), []byte(content), 0o644))
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)
			s := docs[tc.phase].Items(tc.heading)
			if tc.problem {
				require.Error(t, s.Problem)
			} else {
				require.NoError(t, s.Problem)
			}
			assert.Equal(t, tc.expected, errorTexts(docs[tc.phase].CheckCounts(s)))
		})
	}
}

// errorTexts turns errors into text for test comparisons and keeps nil as nil.
func errorTexts(errs []error) []string {
	if len(errs) == 0 {
		return nil
	}
	out := make([]string, len(errs))
	for i, err := range errs {
		out[i] = err.Error()
	}
	return out
}

func TestItemsReadsLocalTasks(t *testing.T) {
	tasks := []string{"M4", "pear-run", "pear-core-and-status"}
	sections := map[artifact.Phase][]string{
		artifact.PhaseIngest:    {"Dependencies and blockers", "Open questions", "Assumptions"},
		artifact.PhaseResearch:  {"Open questions", "Assumptions check"},
		artifact.PhasePlan:      {"Decisions for review", "Phases and steps", "Not planned"},
		artifact.PhaseImplement: {"Phase verification", "Gate", "Deviations"},
		artifact.PhaseVerify:    {"Acceptance criteria", "Findings"},
	}
	for _, task := range tasks {
		t.Run(task, func(t *testing.T) {
			dir := filepath.Join("..", "..", "..", ".agents", "work", task)
			if _, err := os.Stat(dir); err != nil {
				t.Skip("local task folder does not exist")
			}
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)
			for phase, headings := range sections {
				doc := docs[phase]
				require.NotNil(t, doc)
				for _, heading := range headings {
					s := doc.Items(heading)
					require.Empty(t, s.Problem, "%s %s", phase, heading)
					assert.Empty(t, doc.CheckCounts(s), "%s %s", phase, heading)
				}
			}
		})
	}
}
