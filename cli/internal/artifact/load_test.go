package artifact_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestLoadReadsEveryArtifact(t *testing.T) {
	task, err := artifact.Load(filepath.Join("testdata", "finished-task"))

	require.NoError(t, err)
	assert.Equal(t, "finished-task", task.ID)
	require.Len(t, task.Documents, 6)
	assert.True(t, task.Documents[artifact.PhasePlan].Exists())

	require.NotNil(t, task.Ingest)
	assert.Equal(t, 1, task.Ingest.Version)
	assert.Equal(t, artifact.StatusComplete, task.Ingest.Status)
	assert.Equal(t, artifact.GatePass, task.Ingest.Gate)
	assert.Equal(t, 0, task.Ingest.BlockingQuestions)
	assert.Equal(t, "jira:PROJ-123", task.Ingest.Source)

	require.NotNil(t, task.Research)
	assert.Equal(t, 1, task.Research.Version)
	assert.Equal(t, 1, task.Research.BasedOnIngest)
	assert.Equal(t, artifact.StatusComplete, task.Research.Status)
	assert.Equal(t, artifact.GatePass, task.Research.Gate)
	assert.Equal(t, 0, task.Research.BlockingQuestions)
	assert.Equal(t, 0, task.Research.ContradictedAssumptions)

	require.NotNil(t, task.Plan)
	assert.Equal(t, 1, task.Plan.Version)
	assert.Equal(t, 1, task.Plan.BasedOnIngest)
	assert.Equal(t, 1, task.Plan.BasedOnResearch)
	assert.Equal(t, artifact.StatusComplete, task.Plan.Status)
	assert.Equal(t, artifact.ReviewApproved, task.Plan.Review)
	assert.Equal(t, 1, task.Plan.DecisionsForReview)

	require.NotNil(t, task.Implement)
	assert.Equal(t, 1, task.Implement.Version)
	assert.Equal(t, 1, task.Implement.BasedOnPlan)
	assert.Equal(t, artifact.StatusComplete, task.Implement.Status)
	assert.Equal(t, artifact.GatePass, task.Implement.Gate)
	assert.Equal(t, "feat/finished-task", task.Implement.Branch)
	assert.Equal(t, 4, task.Implement.StepsTotal)
	assert.Equal(t, 4, task.Implement.StepsDone)

	require.NotNil(t, task.Verify)
	assert.Equal(t, 1, task.Verify.Version)
	assert.Equal(t, 1, task.Verify.BasedOnPlan)
	assert.Equal(t, 1, task.Verify.BasedOnImplement)
	assert.Equal(t, artifact.StatusComplete, task.Verify.Status)
	assert.Equal(t, artifact.VerdictGo, task.Verify.Verdict)
	assert.Equal(t, artifact.Phase(""), task.Verify.ReturnsTo)
	assert.Equal(t, 0, task.Verify.Blockers)
	assert.Equal(t, 0, task.Verify.NoGoCount)
	assert.Equal(t, "f7a8b9c", task.Verify.VerifiedCommit)

	require.NotNil(t, task.PR)
	assert.Equal(t, 1, task.PR.Version)
	assert.Equal(t, 1, task.PR.BasedOnVerify)
	assert.Equal(t, artifact.StatusComplete, task.PR.Status)
	assert.Equal(t, "https://github.com/owner/repo/pull/42", task.PR.URL)
}

func TestLoadReadsSkillTemplates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "PROJ-123")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for _, phase := range []string{"ingest", "research", "plan", "implement", "verify", "pr"} {
		src := filepath.Join("..", "..", "..", "skills", "pear-"+phase, "assets", phase+".md")
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, phase+".md"), data, 0o644))
	}

	task, err := artifact.Load(dir)

	require.NoError(t, err)
	assert.Equal(t, "PROJ-123", task.ID)
	require.NotNil(t, task.Ingest)
	require.NotNil(t, task.Research)
	require.NotNil(t, task.Plan)
	require.NotNil(t, task.Implement)
	require.NotNil(t, task.Verify)
	require.NotNil(t, task.PR)
	assert.Equal(t, artifact.ReviewPending, task.Plan.Review)
	assert.Equal(t, "Add a retry to the order consumer", task.Documents[artifact.PhaseIngest].Title())
	assert.Equal(t, "feature/PROJ-123", task.Implement.Branch)
	assert.Equal(t, artifact.VerdictGo, task.Verify.Verdict)
	assert.Equal(t, "f7a8b9c", task.Verify.VerifiedCommit)
	assert.Equal(t, 0, task.Verify.NoGoCount)
}

func TestLoadLeavesMissingArtifactsNil(t *testing.T) {
	t.Run("only ingest", func(t *testing.T) {
		dir := copyFixture(t)
		for _, phase := range []string{"research", "plan", "implement", "verify", "pr"} {
			require.NoError(t, os.Remove(filepath.Join(dir, phase+".md")))
		}

		task, err := artifact.Load(dir)

		require.NoError(t, err)
		assert.NotNil(t, task.Ingest)
		assert.Nil(t, task.Research)
		assert.Nil(t, task.Plan)
		assert.Nil(t, task.Implement)
		assert.Nil(t, task.Verify)
		assert.Nil(t, task.PR)
	})

	t.Run("empty folder", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "finished-task")
		require.NoError(t, os.MkdirAll(dir, 0o755))

		task, err := artifact.Load(dir)

		require.NoError(t, err)
		assert.Equal(t, "finished-task", task.ID)
		assert.Nil(t, task.Ingest)
		assert.Nil(t, task.Research)
		assert.Nil(t, task.Plan)
		assert.Nil(t, task.Implement)
		assert.Nil(t, task.Verify)
		assert.Nil(t, task.PR)
	})
}

func TestLoadAcceptsDraftWithoutResultFields(t *testing.T) {
	cases := []struct {
		name    string
		phase   string
		content string
		check   func(t *testing.T, task artifact.Task)
	}{
		{
			name:  "ingest omits result fields",
			phase: "ingest",
			content: "---\n" +
				"task_id: draft-task\n" +
				"phase: ingest\n" +
				"version: 1\n" +
				"status: draft\n" +
				"---\n",
			check: func(t *testing.T, task artifact.Task) {
				require.NotNil(t, task.Ingest)
				assert.Equal(t, artifact.StatusDraft, task.Ingest.Status)
				assert.Equal(t, artifact.Gate(""), task.Ingest.Gate)
				assert.Equal(t, 0, task.Ingest.BlockingQuestions)
			},
		},
		{
			name:  "ingest draft ignores the values it can omit",
			phase: "ingest",
			content: "---\n" +
				"task_id: draft-task\n" +
				"phase: ingest\n" +
				"version: 1\n" +
				"status: draft\n" +
				"gate: maybe\n" +
				"blocking_questions: two\n" +
				"---\n",
			check: func(t *testing.T, task artifact.Task) {
				require.NotNil(t, task.Ingest)
				assert.Equal(t, artifact.Gate(""), task.Ingest.Gate)
				assert.Equal(t, 0, task.Ingest.BlockingQuestions)
			},
		},
		{
			name:  "research omits result fields",
			phase: "research",
			content: "---\n" +
				"task_id: draft-task\n" +
				"phase: research\n" +
				"version: 1\n" +
				"based_on_ingest_version: 1\n" +
				"status: draft\n" +
				"---\n",
			check: func(t *testing.T, task artifact.Task) {
				require.NotNil(t, task.Research)
				assert.Equal(t, artifact.Gate(""), task.Research.Gate)
				assert.Equal(t, 0, task.Research.BlockingQuestions)
				assert.Equal(t, 0, task.Research.ContradictedAssumptions)
			},
		},
		{
			name:  "plan omits review fields",
			phase: "plan",
			content: "---\n" +
				"task_id: draft-task\n" +
				"phase: plan\n" +
				"version: 1\n" +
				"based_on_ingest_version: 1\n" +
				"based_on_research_version: 1\n" +
				"status: draft\n" +
				"---\n",
			check: func(t *testing.T, task artifact.Task) {
				require.NotNil(t, task.Plan)
				assert.Equal(t, artifact.Review(""), task.Plan.Review)
				assert.Equal(t, 0, task.Plan.DecisionsForReview)
			},
		},
		{
			name:  "verify omits verdict fields",
			phase: "verify",
			content: "---\n" +
				"task_id: draft-task\n" +
				"phase: verify\n" +
				"version: 1\n" +
				"based_on_plan_version: 1\n" +
				"based_on_implement_version: 1\n" +
				"status: draft\n" +
				"---\n",
			check: func(t *testing.T, task artifact.Task) {
				require.NotNil(t, task.Verify)
				assert.Equal(t, artifact.Verdict(""), task.Verify.Verdict)
				assert.Equal(t, artifact.Phase(""), task.Verify.ReturnsTo)
				assert.Equal(t, 0, task.Verify.Blockers)
				assert.Equal(t, 0, task.Verify.NoGoCount)
				assert.Equal(t, "", task.Verify.VerifiedCommit)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "draft-task")
			require.NoError(t, os.MkdirAll(dir, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, tc.phase+".md"), []byte(tc.content), 0o644))

			task, err := artifact.Load(dir)

			require.NoError(t, err)
			tc.check(t, task)
		})
	}
}

func TestLoadNamesFileAndProblem(t *testing.T) {
	cases := []struct {
		name    string
		edits   []textEdit
		wantErr string
	}{
		{
			name:    "no frontmatter",
			edits:   []textEdit{{file: "ingest.md", old: "---\n", new: ""}},
			wantErr: `ingest.md: no frontmatter between two "---" lines`,
		},
		{
			name:    "yaml that does not parse",
			edits:   []textEdit{{file: "ingest.md", old: "gate: pass                   # pass | block", new: "gate: [pass"}},
			wantErr: "ingest.md: read frontmatter: ",
		},
		{
			name:    "duplicate field",
			edits:   []textEdit{{file: "ingest.md", old: "phase: ingest\n", new: "phase: ingest\nphase: ingest\n"}},
			wantErr: "ingest.md: read frontmatter: ",
		},
		{
			name:    "missing field",
			edits:   []textEdit{{file: "ingest.md", old: "gate: pass                   # pass | block\n", new: ""}},
			wantErr: `ingest.md: field "gate": missing value`,
		},
		{
			name:    "empty field",
			edits:   []textEdit{{file: "ingest.md", old: "gate: pass                   # pass | block", new: "gate:"}},
			wantErr: `ingest.md: field "gate": missing value`,
		},
		{
			name:    "unknown value",
			edits:   []textEdit{{file: "ingest.md", old: "gate: pass                   # pass | block", new: "gate: maybe"}},
			wantErr: `ingest.md: field "gate": unknown value "maybe", want pass or block`,
		},
		{
			name:    "invalid number",
			edits:   []textEdit{{file: "ingest.md", old: "version: 1", new: "version: two"}},
			wantErr: `ingest.md: field "version": invalid value "two", want an integer of 1 or more`,
		},
		{
			name:    "different task id",
			edits:   []textEdit{{file: "ingest.md", old: "task_id: finished-task", new: "task_id: other"}},
			wantErr: `ingest.md: field "task_id": value "other", want "finished-task"`,
		},
		{
			name:    "different phase",
			edits:   []textEdit{{file: "ingest.md", old: "phase: ingest", new: "phase: plan"}},
			wantErr: `ingest.md: field "phase": value "plan", want "ingest"`,
		},
		{
			name: "value that must be empty",
			edits: []textEdit{
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: plan"},
			},
			wantErr: `verify.md: field "returns_to": value "plan", want empty for GO`,
		},
		{
			name:    "commit format",
			edits:   []textEdit{{file: "verify.md", old: "verified_commit: f7a8b9c", new: "verified_commit: HEAD"}},
			wantErr: `verify.md: field "verified_commit": invalid value "HEAD", want 7 to 64 lowercase hexadecimal characters`,
		},
		{
			name: "version from the future",
			edits: []textEdit{
				{file: "ingest.md", old: "version: 1", new: "version: 2"},
				{file: "research.md", old: "based_on_ingest_version: 1", new: "based_on_ingest_version: 3"},
			},
			wantErr: `research.md: field "based_on_ingest_version": value 3 is newer than version 2 of ingest.md`,
		},
		{
			name: "NO_GO without returns_to",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: NO_GO"},
				{file: "verify.md", old: "blockers: 0", new: "blockers: 1"},
				{file: "verify.md", old: "no_go_count: 0", new: "no_go_count: 1"},
			},
			wantErr: `verify.md: field "returns_to": missing value`,
		},
		{
			name: "NO_GO with unknown returns_to",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: NO_GO"},
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: somewhere"},
				{file: "verify.md", old: "blockers: 0", new: "blockers: 1"},
				{file: "verify.md", old: "no_go_count: 0", new: "no_go_count: 1"},
			},
			wantErr: `verify.md: field "returns_to": unknown value "somewhere", want ingest, plan or implement`,
		},
		{
			name: "NO_GO without blockers",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: NO_GO"},
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: implement"},
				{file: "verify.md", old: "blockers: 0\n", new: ""},
				{file: "verify.md", old: "no_go_count: 0", new: "no_go_count: 1"},
			},
			wantErr: `verify.md: field "blockers": missing value`,
		},
		{
			name: "NO_GO without no_go_count",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: NO_GO"},
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: implement"},
				{file: "verify.md", old: "blockers: 0", new: "blockers: 1"},
				{file: "verify.md", old: "no_go_count: 0               # NO_GO verdicts in a row for this plan version, 0 for GO and SKIPPED\n", new: ""},
			},
			wantErr: `verify.md: field "no_go_count": missing value`,
		},
		{
			name: "NO_GO with zero no_go_count",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: NO_GO"},
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: implement"},
				{file: "verify.md", old: "blockers: 0", new: "blockers: 1"},
				{file: "verify.md", old: "no_go_count: 0", new: "no_go_count: 0"},
			},
			wantErr: `verify.md: field "no_go_count": invalid value "0", want an integer of 1 or more`,
		},
		{
			name: "NO_GO with invalid no_go_count",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: NO_GO"},
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: implement"},
				{file: "verify.md", old: "blockers: 0", new: "blockers: 1"},
				{file: "verify.md", old: "no_go_count: 0", new: "no_go_count: two"},
			},
			wantErr: `verify.md: field "no_go_count": invalid value "two", want an integer of 1 or more`,
		},
		{
			name: "SKIPPED without skipped_by",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: SKIPPED"},
			},
			wantErr: `verify.md: field "skipped_by": missing value`,
		},
		{
			name: "SKIPPED with skipped_by not user",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: SKIPPED"},
				{file: "verify.md", old: "skipped_by:                  # user, only when verdict is SKIPPED", new: "skipped_by: agent"},
			},
			wantErr: `verify.md: field "skipped_by": unknown value "agent", want user`,
		},
		{
			name: "SKIPPED with returns_to not empty",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: SKIPPED"},
				{file: "verify.md", old: "skipped_by:                  # user, only when verdict is SKIPPED", new: "skipped_by: user"},
				{file: "verify.md", old: "returns_to:                  # ingest | plan | implement, only when verdict is NO_GO", new: "returns_to: plan"},
			},
			wantErr: `verify.md: field "returns_to": value "plan", want empty for SKIPPED`,
		},
		{
			name: "GO without verified_commit",
			edits: []textEdit{
				{file: "verify.md", old: "verified_commit: f7a8b9c\n", new: ""},
			},
			wantErr: `verify.md: field "verified_commit": missing value`,
		},
		{
			name: "pr complete without pr_url",
			edits: []textEdit{
				{file: "pr.md", old: "pr_url: https://github.com/owner/repo/pull/42\n", new: ""},
			},
			wantErr: `pr.md: field "pr_url": missing value`,
		},
		{
			name: "pr failed without pr_url loads",
			edits: []textEdit{
				{file: "pr.md", old: "status: complete             # complete | failed", new: "status: failed"},
				{file: "pr.md", old: "pr_url: https://github.com/owner/repo/pull/42\n", new: ""},
			},
			wantErr: "",
		},
		{
			name: "GO ignores no_go_count",
			edits: []textEdit{
				{file: "verify.md", old: "no_go_count: 0", new: "no_go_count: two"},
			},
			wantErr: "",
		},
		{
			name: "SKIPPED ignores verified_commit",
			edits: []textEdit{
				{file: "verify.md", old: "verdict: GO                  # GO | NO_GO | SKIPPED", new: "verdict: SKIPPED"},
				{file: "verify.md", old: "skipped_by:                  # user, only when verdict is SKIPPED", new: "skipped_by: user"},
				{file: "verify.md", old: "verified_commit: f7a8b9c", new: "verified_commit: HEAD"},
			},
			wantErr: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := copyFixture(t)
			applyEdits(t, dir, tc.edits)

			_, err := artifact.Load(dir)

			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestLoadErrorNamesTheFile(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		edits []textEdit
	}{
		{
			name:  "broken frontmatter",
			file:  "ingest.md",
			edits: []textEdit{{file: "ingest.md", old: "---\n", new: ""}},
		},
		{
			name:  "wrong field",
			file:  "ingest.md",
			edits: []textEdit{{file: "ingest.md", old: "gate: pass                   # pass | block", new: "gate: maybe"}},
		},
		{
			name: "wrong version",
			file: "research.md",
			edits: []textEdit{
				{file: "ingest.md", old: "version: 1", new: "version: 2"},
				{file: "research.md", old: "based_on_ingest_version: 1", new: "based_on_ingest_version: 3"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := copyFixture(t)
			applyEdits(t, dir, tc.edits)

			_, err := artifact.Load(dir)

			require.Error(t, err)
			fileErr, ok := errors.AsType[*artifact.FileError](err)
			require.True(t, ok)
			assert.Equal(t, tc.file, fileErr.File)
			assert.NotEmpty(t, fileErr.Error())
		})
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	dir := copyFixture(t)
	applyEdits(t, dir, []textEdit{
		{file: "ingest.md", old: "gate: pass                   # pass | block", new: "gate: maybe"},
		{file: "research.md", old: "gate: pass                   # pass | block", new: "gate: maybe"},
	})

	task, err := artifact.Load(dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `ingest.md: field "gate": unknown value "maybe"`)
	assert.Contains(t, err.Error(), `research.md: field "gate": unknown value "maybe"`)
	assert.Equal(t, artifact.Task{}, task)
}

func TestLoadReadsNoGoCountFromSkillTemplate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "skills", "pear-verify", "assets", "verify.md"))
	require.NoError(t, err)
	template := string(data)
	require.Contains(t, template, "no_go_count: 0")

	modified := strings.Replace(template, "verdict: GO", "verdict: NO_GO", 1)
	modified = strings.Replace(modified, "returns_to:", "returns_to: implement", 1)
	modified = strings.Replace(modified, "blockers: 0", "blockers: 1", 1)
	modified = strings.Replace(modified, "no_go_count: 0", "no_go_count: 1", 1)

	dir := filepath.Join(t.TempDir(), "PROJ-123")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "verify.md"), []byte(modified), 0o644))

	task, err := artifact.Load(dir)

	require.NoError(t, err)
	require.NotNil(t, task.Verify)
	assert.Equal(t, artifact.VerdictNoGo, task.Verify.Verdict)
	assert.Equal(t, artifact.PhaseImplement, task.Verify.ReturnsTo)
	assert.Equal(t, 1, task.Verify.Blockers)
	assert.Equal(t, 1, task.Verify.NoGoCount)
}

type textEdit struct {
	file string
	old  string
	new  string
}

func copyFixture(t *testing.T) string {
	t.Helper()

	dst := filepath.Join(t.TempDir(), "finished-task")
	require.NoError(t, os.CopyFS(dst, os.DirFS(filepath.Join("testdata", "finished-task"))))
	return dst
}

func applyEdits(t *testing.T, dir string, edits []textEdit) {
	t.Helper()

	for _, e := range edits {
		path := filepath.Join(dir, e.file)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		content := string(data)
		require.Contains(t, content, e.old, "edit of %s", e.file)
		content = strings.Replace(content, e.old, e.new, 1)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
}

func TestLoadReadsCommitFields(t *testing.T) {
	const head = "---\n" +
		"task_id: commit-task\n" +
		"phase: implement\n" +
		"version: 1\n" +
		"based_on_plan_version: 1\n" +
		"status: complete\n" +
		"gate: pass\n" +
		"branch: feat/commit-task\n" +
		"steps_total: 1\n" +
		"steps_done: 1\n" +
		"deviations: 0\n"
	const tail = "---\n"

	cases := []struct {
		name        string
		fields      string
		wantBase    string
		wantBranch  string
		wantCommits []string
		wantErr     string
	}{
		{
			name:        "base commit and two commits",
			fields:      "base_commit: a1b2c3d\ncommits: [d4e5f6a, f7a8b9c]\n",
			wantBase:    "a1b2c3d",
			wantCommits: []string{"d4e5f6a", "f7a8b9c"},
		},
		{
			name:        "empty commits",
			fields:      "base_commit: a1b2c3d\ncommits: []\n",
			wantBase:    "a1b2c3d",
			wantCommits: []string{},
		},
		{
			name:        "optional base branch",
			fields:      "base_commit: a1b2c3d\nbase_branch: main-cli\ncommits: []\n",
			wantBase:    "a1b2c3d",
			wantBranch:  "main-cli",
			wantCommits: []string{},
		},
		{
			name:        "no commits field",
			fields:      "base_commit: a1b2c3d\n",
			wantBase:    "a1b2c3d",
			wantCommits: nil,
		},
		{
			name:    "commit that is not a hash",
			fields:  "base_commit: a1b2c3d\ncommits: [HEAD]\n",
			wantErr: `field "commits": invalid value "HEAD"`,
		},
		{
			name:    "commits is not a list",
			fields:  "base_commit: a1b2c3d\ncommits: d4e5f6a\n",
			wantErr: `field "commits": invalid value "d4e5f6a"`,
		},
		{
			name:    "missing base_commit",
			fields:  "commits: []\n",
			wantErr: `field "base_commit": missing value`,
		},
		{
			name:    "base_commit that is not a hash",
			fields:  "base_commit: HEAD\ncommits: []\n",
			wantErr: `field "base_commit": invalid value "HEAD"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "commit-task")
			require.NoError(t, os.MkdirAll(dir, 0o755))
			content := head + tc.fields + tail
			require.NoError(t, os.WriteFile(filepath.Join(dir, "implement.md"), []byte(content), 0o644))

			task, err := artifact.Load(dir)

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, task.Implement)
			assert.Equal(t, tc.wantBase, task.Implement.BaseCommit)
			assert.Equal(t, tc.wantBranch, task.Implement.BaseBranch)
			assert.Equal(t, tc.wantCommits, task.Implement.Commits)
		})
	}
}

func TestFileErrors(t *testing.T) {
	first := &artifact.FileError{File: "ingest.md", Err: errors.New("first")}
	second := &artifact.FileError{File: "plan.md", Err: errors.New("second")}
	err := errors.Join(errors.New("other"), errors.Join(first, second))

	got := artifact.FileErrors(err)

	assert.Equal(t, []*artifact.FileError{first, second}, got)
	assert.Empty(t, artifact.FileErrors(errors.New("plain")))
}
