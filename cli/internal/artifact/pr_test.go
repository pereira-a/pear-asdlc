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

const prTaskID = "pr-task"
const prHeadCommit = "f7a8b9c0123456789abcdef0123456789abcdef0"

const preparedPR = "---\n" +
	"task_id: pr-task\n" +
	"phase: pr\n" +
	"version: 1\n" +
	"based_on_verify_version: 1\n" +
	"status: prepared\n" +
	"review: pending\n" +
	"approval:\n" +
	"head_commit: " + prHeadCommit + "\n" +
	"base: main\n" +
	"head: feat/pr-task\n" +
	"state: draft\n" +
	"labels: []\n" +
	"reviewers: []\n" +
	"pr_url:\n" +
	"pr_number:\n" +
	"failure:\n" +
	"created_at: 2026-12-19T10:00:00Z\n" +
	"model: test\n" +
	"---\n\n" +
	"# PR: Test\n\n" +
	"## Conventions used\n\n" +
	"| Part | Source |\n" +
	"|------|--------|\n" +
	"| Title format | AGENTS.md |\n\n" +
	"## Needs attention\n\n" +
	"None.\n\n" +
	"## Changelog\n\n" +
	"| Version | Change |\n" +
	"|---------|--------|\n" +
	"| 1 | Pull request prepared |\n\n" +
	"## Title\n\n" +
	"`feat: add thing (PROJ-123)`\n\n" +
	"## Description\n\n" +
	"The description.\n\n" +
	"## Changes\n\n" +
	"- One change.\n"

func TestLoadReadsPreparedPR(t *testing.T) {
	t.Run("valid file", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)

		task, err := artifact.Load(dir)

		require.NoError(t, err)
		require.NotNil(t, task.PR)
		assert.Equal(t, 1, task.PR.Version)
		assert.Equal(t, 1, task.PR.BasedOnVerify)
		assert.Equal(t, artifact.StatusPrepared, task.PR.Status)
		assert.Equal(t, artifact.ReviewPending, task.PR.Review)
		assert.Equal(t, "", task.PR.Approval)
		assert.Equal(t, prHeadCommit, task.PR.HeadCommit)
		assert.Equal(t, "main", task.PR.Base)
		assert.Equal(t, "feat/pr-task", task.PR.Head)
		assert.Equal(t, "draft", task.PR.State)
		assert.Equal(t, []string{}, task.PR.Labels)
		assert.Equal(t, []string{}, task.PR.Reviewers)
		assert.Equal(t, "feat: add thing (PROJ-123)", task.PR.Title)
		assert.True(t, strings.HasPrefix(task.PR.Digest, "sha256:"))
		assert.Len(t, task.PR.Digest, len("sha256:")+64)
		assert.False(t, task.PR.Approved())
	})

	t.Run("description with its own headings", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)

		task, err := artifact.Load(dir)

		require.NoError(t, err)
		require.NotNil(t, task.PR)
		assert.Equal(t, "The description.\n\n## Changes\n\n- One change.", task.PR.Description)
	})

	t.Run("old failed file", func(t *testing.T) {
		content := "---\n" +
			"task_id: pr-task\n" +
			"phase: pr\n" +
			"version: 1\n" +
			"based_on_verify_version: 1\n" +
			"status: failed\n" +
			"failure: the push failed\n" +
			"---\n"
		dir := writePRFile(t, content)

		task, err := artifact.Load(dir)

		require.NoError(t, err)
		require.NotNil(t, task.PR)
		assert.Equal(t, artifact.StatusFailed, task.PR.Status)
		assert.Equal(t, "the push failed", task.PR.Failure)
	})

	t.Run("complete with head_commit requires pr_url", func(t *testing.T) {
		content := strings.Replace(preparedPR,
			"status: prepared\n", "status: complete\n", 1)
		content = strings.Replace(content,
			"review: pending\n", "review: approved\n", 1)
		content = strings.Replace(content,
			"approval:\n", "approval: sha256:stale\n", 1)
		dir := writePRFile(t, content)

		_, err := artifact.Load(dir)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `field "pr_url"`)
	})

	errorCases := []struct {
		name    string
		old     string
		new     string
		wantErr string
	}{
		{
			name:    "review missing",
			old:     "review: pending\n",
			new:     "",
			wantErr: `field "review": missing value`,
		},
		{
			name:    "review unknown",
			old:     "review: pending",
			new:     "review: maybe",
			wantErr: `field "review": unknown value "maybe"`,
		},
		{
			name:    "head_commit missing",
			old:     "head_commit: " + prHeadCommit + "\n",
			new:     "",
			wantErr: `field "head_commit": missing value`,
		},
		{
			name:    "head_commit too short",
			old:     "head_commit: " + prHeadCommit,
			new:     "head_commit: f7a8b9c",
			wantErr: `field "head_commit": invalid value "f7a8b9c"`,
		},
		{
			name:    "head_commit not a commit",
			old:     "head_commit: " + prHeadCommit,
			new:     "head_commit: " + strings.Repeat("z", 40),
			wantErr: `field "head_commit": invalid value`,
		},
		{
			name:    "base missing",
			old:     "base: main\n",
			new:     "",
			wantErr: `field "base": missing value`,
		},
		{
			name:    "head missing",
			old:     "head: feat/pr-task\n",
			new:     "",
			wantErr: `field "head": missing value`,
		},
		{
			name:    "base equal to head",
			old:     "head: feat/pr-task",
			new:     "head: main",
			wantErr: `field "head"`,
		},
		{
			name:    "state missing",
			old:     "state: draft\n",
			new:     "",
			wantErr: `field "state": missing value`,
		},
		{
			name:    "state unknown",
			old:     "state: draft",
			new:     "state: open",
			wantErr: `field "state": unknown value "open"`,
		},
		{
			name:    "labels missing",
			old:     "labels: []\n",
			new:     "",
			wantErr: `field "labels": missing value`,
		},
		{
			name:    "labels not a list",
			old:     "labels: []",
			new:     "labels: bug",
			wantErr: `field "labels": invalid value`,
		},
		{
			name:    "reviewers missing",
			old:     "reviewers: []\n",
			new:     "",
			wantErr: `field "reviewers": missing value`,
		},
		{
			name:    "title without code span",
			old:     "`feat: add thing (PROJ-123)`",
			new:     "feat: add thing (PROJ-123)",
			wantErr: `section "Title"`,
		},
		{
			name:    "title with two code spans",
			old:     "`feat: add thing (PROJ-123)`",
			new:     "`feat` and `thing`",
			wantErr: `section "Title"`,
		},
		{
			name:    "empty description",
			old:     "The description.\n\n## Changes\n\n- One change.\n",
			new:     "",
			wantErr: `section "Description"`,
		},
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			content := strings.Replace(preparedPR, tc.old, tc.new, 1)
			require.NotEqual(t, preparedPR, content)
			dir := writePRFile(t, content)

			_, err := artifact.Load(dir)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}

	t.Run("head not the implement branch", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)
		implement := "---\n" +
			"task_id: pr-task\n" +
			"phase: implement\n" +
			"version: 1\n" +
			"based_on_plan_version: 1\n" +
			"status: complete\n" +
			"gate: pass\n" +
			"branch: feat/other\n" +
			"base_commit: a1b2c3d\n" +
			"commits: []\n" +
			"steps_total: 1\n" +
			"steps_done: 1\n" +
			"deviations: 0\n" +
			"---\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "implement.md"), []byte(implement), 0o644))

		_, err := artifact.Load(dir)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `pr.md: field "head"`)
		assert.Contains(t, err.Error(), "feat/pr-task")
		assert.Contains(t, err.Error(), "feat/other")
	})
}

func TestPRApproval(t *testing.T) {
	digestOf := func(t *testing.T, content string) string {
		t.Helper()
		dir := writePRFile(t, content)
		task, err := artifact.Load(dir)
		require.NoError(t, err)
		require.NotNil(t, task.PR)
		return task.PR.Digest
	}

	approvedContent := func(t *testing.T, change func(string) string) string {
		t.Helper()
		digest := digestOf(t, preparedPR)
		content := strings.Replace(preparedPR,
			"review: pending\n", "review: approved\n", 1)
		content = strings.Replace(content,
			"approval:\n", "approval: "+digest+"\n", 1)
		if change != nil {
			content = change(content)
		}
		return content
	}

	cases := []struct {
		name    string
		content func(t *testing.T) string
		want    bool
	}{
		{
			name:    "valid digest",
			content: func(t *testing.T) string { return approvedContent(t, nil) },
			want:    true,
		},
		{
			name: "approval without digest",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "approval: sha256:", "approval: plain:", 1)
				})
			},
			want: false,
		},
		{
			name: "changed title",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "`feat: add thing (PROJ-123)`", "`feat: add other (PROJ-123)`", 1)
				})
			},
			want: false,
		},
		{
			name: "changed description",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "The description.", "Other description.", 1)
				})
			},
			want: false,
		},
		{
			name: "changed base",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "base: main", "base: develop", 1)
				})
			},
			want: false,
		},
		{
			name: "changed head commit",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, prHeadCommit, "1234567890abcdef1234567890abcdef12345678", 1)
				})
			},
			want: false,
		},
		{
			name: "changed state",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "state: draft", "state: ready", 1)
				})
			},
			want: false,
		},
		{
			name: "changed label",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "labels: []", "labels: [bug]", 1)
				})
			},
			want: false,
		},
		{
			name: "changed reviewer",
			content: func(t *testing.T) string {
				return approvedContent(t, func(s string) string {
					return strings.Replace(s, "reviewers: []", "reviewers: [alice]", 1)
				})
			},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writePRFile(t, tc.content(t))

			task, err := artifact.Load(dir)

			require.NoError(t, err)
			require.NotNil(t, task.PR)
			assert.Equal(t, tc.want, task.PR.Approved())
		})
	}
}

func TestPRDigestStable(t *testing.T) {
	withFence := strings.Replace(preparedPR,
		"The description.\n\n## Changes\n\n- One change.\n",
		"The description.\n\n"+
			"```text\n## Inside a fence\n```\n\n"+
			"### Detail one\n\nBody one.\n\n"+
			"## Changes\n\n- One change.\n\n"+
			"### Detail two\n\nBody two.\n", 1)
	require.NotEqual(t, preparedPR, withFence)

	dir := writePRFile(t, withFence)
	task, err := artifact.Load(dir)
	require.NoError(t, err)
	require.NotNil(t, task.PR)

	assert.Equal(t, "The description.\n\n"+
		"```text\n## Inside a fence\n```\n\n"+
		"### Detail one\n\nBody one.\n\n"+
		"## Changes\n\n- One change.\n\n"+
		"### Detail two\n\nBody two.", task.PR.Description)
	assert.Equal(t, "sha256:a5b761f0c7374db9cfaa7ba645e25ff8a55721c58ce7e92917505d1faf017127", task.PR.Digest)
}

func TestApprovePR(t *testing.T) {
	loadPR := func(t *testing.T, dir string) *artifact.PR {
		t.Helper()
		task, err := artifact.Load(dir)
		require.NoError(t, err)
		require.NotNil(t, task.PR)
		return task.PR
	}
	bodyOf := func(content string) string {
		parts := strings.SplitN(content, "---\n", 3)
		if len(parts) < 3 {
			return ""
		}
		return parts[2]
	}

	t.Run("approves the digest and keeps the body", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)
		digest := loadPR(t, dir).Digest

		err := artifact.ApprovePR(dir, digest)

		require.NoError(t, err)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		pr := loadPR(t, dir)
		assert.Equal(t, artifact.StatusPrepared, pr.Status)
		assert.Equal(t, artifact.ReviewApproved, pr.Review)
		assert.Equal(t, digest, pr.Approval)
		assert.Equal(t, "", pr.Failure)
		assert.True(t, pr.Approved())
		assert.Equal(t, bodyOf(preparedPR), bodyOf(string(data)))
	})

	t.Run("clears an old failure", func(t *testing.T) {
		content := strings.Replace(preparedPR,
			"failure:\n", "failure: old failure\n", 1)
		dir := writePRFile(t, content)
		digest := loadPR(t, dir).Digest

		err := artifact.ApprovePR(dir, digest)

		require.NoError(t, err)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		pr := loadPR(t, dir)
		assert.Equal(t, digest, pr.Approval)
		assert.Equal(t, "", pr.Failure)
		assert.True(t, pr.Approved())
		assert.Equal(t, bodyOf(preparedPR), bodyOf(string(data)))
	})

	t.Run("changed pr returns ErrPRChanged", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)
		digest := loadPR(t, dir).Digest
		changed := strings.Replace(preparedPR, "The description.", "Other description.", 1)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "pr.md"), []byte(changed), 0o644))

		err := artifact.ApprovePR(dir, digest)

		require.Error(t, err)
		assert.True(t, errors.Is(err, artifact.ErrPRChanged))
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Equal(t, changed, string(data))
	})
}

func TestRejectPR(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		rejected, err := artifact.RejectPR(t.TempDir(), []byte(preparedPR), "")

		require.NoError(t, err)
		assert.False(t, rejected)
	})

	t.Run("file equal to before", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)

		rejected, err := artifact.RejectPR(dir, []byte(preparedPR), "")

		require.NoError(t, err)
		assert.False(t, rejected)
	})

	t.Run("open approval for the same digest", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)
		task, err := artifact.Load(dir)
		require.NoError(t, err)
		digest := task.PR.Digest
		content := strings.Replace(preparedPR,
			"review: pending\n", "review: approved\n", 1)
		content = strings.Replace(content,
			"approval:\n", "approval: "+digest+"\n", 1)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "pr.md"), []byte(content), 0o644))

		rejected, err := artifact.RejectPR(dir, []byte(preparedPR), digest)

		require.NoError(t, err)
		assert.False(t, rejected)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Equal(t, content, string(data))
	})

	t.Run("complete for the same url", func(t *testing.T) {
		before := "---\n" +
			"task_id: pr-task\n" +
			"phase: pr\n" +
			"version: 1\n" +
			"based_on_verify_version: 1\n" +
			"status: complete\n" +
			"pr_url: https://example.com/pr/1\n" +
			"---\n"
		current := strings.Replace(before, "version: 1", "version: 2", 1)
		dir := writePRFile(t, current)

		rejected, err := artifact.RejectPR(dir, []byte(before), "")

		require.NoError(t, err)
		assert.False(t, rejected)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Equal(t, current, string(data))
	})

	t.Run("other complete becomes failed", func(t *testing.T) {
		content := strings.Replace(preparedPR,
			"status: prepared\n", "status: complete\n", 1)
		content = strings.Replace(content,
			"pr_url:\n", "pr_url: https://example.com/pr/1\n", 1)
		content = strings.Replace(content,
			"pr_number:\n", "pr_number: 1\n", 1)
		content = strings.Replace(content,
			"review: pending\n", "review: approved\n", 1)
		content = strings.Replace(content,
			"approval:\n", "approval: sha256:stale\n", 1)
		dir := writePRFile(t, content)

		rejected, err := artifact.RejectPR(dir, []byte(preparedPR), "")

		require.NoError(t, err)
		assert.True(t, rejected)
		task, loadErr := artifact.Load(dir)
		require.NoError(t, loadErr)
		pr := task.PR
		assert.Equal(t, artifact.StatusFailed, pr.Status)
		assert.Equal(t, artifact.ReviewPending, pr.Review)
		assert.Equal(t, "", pr.Approval)
		assert.Equal(t, "", pr.URL)
		assert.Equal(t, "the agent recorded the pull request https://example.com/pr/1 with content that you did not approve", pr.Failure)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.NotContains(t, string(data), "pr_number: 1")
	})

	t.Run("failure text with quotes", func(t *testing.T) {
		url := `https://example.com/pull/"42"`
		content := strings.Replace(preparedPR,
			"status: prepared\n", "status: complete\n", 1)
		content = strings.Replace(content,
			"pr_url:\n", "pr_url: "+url+"\n", 1)
		content = strings.Replace(content,
			"review: pending\n", "review: approved\n", 1)
		content = strings.Replace(content,
			"approval:\n", "approval: sha256:stale\n", 1)
		dir := writePRFile(t, content)

		rejected, err := artifact.RejectPR(dir, []byte(preparedPR), "")

		require.NoError(t, err)
		assert.True(t, rejected)
		task, loadErr := artifact.Load(dir)
		require.NoError(t, loadErr)
		assert.Equal(t, `the agent recorded the pull request `+url+` with content that you did not approve`, task.PR.Failure)
	})

	t.Run("agent approval", func(t *testing.T) {
		content := strings.Replace(preparedPR,
			"review: pending\n", "review: approved\n", 1)
		dir := writePRFile(t, content)

		rejected, err := artifact.RejectPR(dir, []byte(preparedPR), "")

		require.NoError(t, err)
		assert.True(t, rejected)
		task, loadErr := artifact.Load(dir)
		require.NoError(t, loadErr)
		assert.Equal(t, artifact.ReviewPending, task.PR.Review)
		assert.Equal(t, "", task.PR.Approval)
	})

	t.Run("agent approval value without review", func(t *testing.T) {
		content := strings.Replace(preparedPR,
			"approval:\n", "approval: sha256:agent\n", 1)
		dir := writePRFile(t, content)

		rejected, err := artifact.RejectPR(dir, []byte(preparedPR), "")

		require.NoError(t, err)
		assert.True(t, rejected)
		task, loadErr := artifact.Load(dir)
		require.NoError(t, loadErr)
		assert.Equal(t, "", task.PR.Approval)
		assert.Equal(t, artifact.ReviewPending, task.PR.Review)
	})

	t.Run("other file is left alone", func(t *testing.T) {
		dir := writePRFile(t, preparedPR)

		rejected, err := artifact.RejectPR(dir, []byte("other"), "")

		require.NoError(t, err)
		assert.False(t, rejected)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Equal(t, preparedPR, string(data))
	})
}

// writePRFile writes pr.md into a task folder named pr-task.
func writePRFile(t *testing.T, content string) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), prTaskID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pr.md"), []byte(content), 0o644))
	return dir
}
