package artifact_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestSetReview(t *testing.T) {
	t.Run("approve changes only the review line", func(t *testing.T) {
		dir := writePlan(t, "---\n"+
			"task_id: plan-task\n"+
			"phase: plan\n"+
			"version: 1\n"+
			"review: pending              # pending | approved\n"+
			"other: value\n"+
			"---\n\n"+
			"# Plan\n\n## Summary\n\nA summary.\n")

		require.NoError(t, artifact.SetReview(dir, artifact.ReviewApproved))

		got, err := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, err)
		want := "---\n" +
			"task_id: plan-task\n" +
			"phase: plan\n" +
			"version: 1\n" +
			"review: approved\n" +
			"other: value\n" +
			"---\n\n" +
			"# Plan\n\n## Summary\n\nA summary.\n"
		assert.Equal(t, want, string(got))
	})

	t.Run("review value in quotes", func(t *testing.T) {
		dir := writePlan(t, "---\n"+
			"task_id: plan-task\n"+
			"phase: plan\n"+
			"version: 1\n"+
			"review: \"pending\"\n"+
			"---\n")

		require.NoError(t, artifact.SetReview(dir, artifact.ReviewApproved))

		got, err := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, err)
		assert.Contains(t, string(got), "\nreview: approved\n")
	})

	t.Run("no review field", func(t *testing.T) {
		dir := writePlan(t, "---\n"+
			"task_id: plan-task\n"+
			"phase: plan\n"+
			"version: 1\n"+
			"---\n")

		err := artifact.SetReview(dir, artifact.ReviewApproved)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "review")
		assert.Contains(t, err.Error(), "plan.md")
	})
}

func TestRejectApproval(t *testing.T) {
	t.Run("changed approved plan becomes pending", func(t *testing.T) {
		dir := writePlan(t, "---\n"+
			"task_id: plan-task\n"+
			"phase: plan\n"+
			"version: 2\n"+
			"review: approved\n"+
			"---\n")
		before := []byte("---\n" +
			"task_id: plan-task\n" +
			"phase: plan\n" +
			"version: 1\n" +
			"review: pending\n" +
			"---\n")

		rejected, err := artifact.RejectApproval(dir, before)

		require.NoError(t, err)
		assert.True(t, rejected)
		got, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, readErr)
		assert.Contains(t, string(got), "\nreview: pending\n")
		assert.NotContains(t, string(got), "review: approved")
	})

	t.Run("same bytes", func(t *testing.T) {
		content := "---\n" +
			"task_id: plan-task\n" +
			"phase: plan\n" +
			"version: 2\n" +
			"review: approved\n" +
			"---\n"
		dir := writePlan(t, content)

		rejected, err := artifact.RejectApproval(dir, []byte(content))

		require.NoError(t, err)
		assert.False(t, rejected)
		got, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, readErr)
		assert.Equal(t, content, string(got))
	})

	t.Run("changed pending plan", func(t *testing.T) {
		content := "---\n" +
			"task_id: plan-task\n" +
			"phase: plan\n" +
			"version: 2\n" +
			"review: pending\n" +
			"---\n"
		dir := writePlan(t, content)
		before := []byte("---\n" +
			"task_id: plan-task\n" +
			"phase: plan\n" +
			"version: 1\n" +
			"review: pending\n" +
			"---\n")

		rejected, err := artifact.RejectApproval(dir, before)

		require.NoError(t, err)
		assert.False(t, rejected)
		got, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, readErr)
		assert.Equal(t, content, string(got))
	})

	t.Run("missing file", func(t *testing.T) {
		rejected, err := artifact.RejectApproval(t.TempDir(), []byte("---\n---\n"))

		require.NoError(t, err)
		assert.False(t, rejected)
	})
}

func writePlan(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(content), 0o644))
	return dir
}
