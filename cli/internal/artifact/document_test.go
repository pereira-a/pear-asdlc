package artifact_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestDocumentFields(t *testing.T) {
	docs, err := artifact.ReadDocuments(filepath.Join("testdata", "finished-task"))
	require.NoError(t, err)

	t.Run("verify fields in file order", func(t *testing.T) {
		verify := docs[artifact.PhaseVerify]
		require.True(t, verify.Exists())

		fields := verify.Fields()
		names := make([]string, 0, len(fields))
		for _, field := range fields {
			names = append(names, field.Name)
		}
		assert.Equal(t, []string{
			"task_id", "phase", "version", "based_on_plan_version",
			"based_on_implement_version", "status", "verdict", "skipped_by",
			"skip_reason", "returns_to", "blockers", "no_go_count", "notes",
			"verified_commit", "created_at", "model",
		}, names)

		var skippedBy artifact.Field
		found := false
		for _, field := range fields {
			if field.Name == "skipped_by" {
				skippedBy = field
				found = true
			}
		}
		require.True(t, found)
		assert.Empty(t, skippedBy.Value)
	})

	t.Run("sequence field", func(t *testing.T) {
		implement := docs[artifact.PhaseImplement]
		require.True(t, implement.Exists())

		var commits artifact.Field
		found := false
		for _, field := range implement.Fields() {
			if field.Name == "commits" {
				commits = field
				found = true
			}
		}
		require.True(t, found)
		assert.Equal(t, "d4e5f6a", commits.Value)
	})

	t.Run("missing file", func(t *testing.T) {
		emptyDocs, err := artifact.ReadDocuments(t.TempDir())
		require.NoError(t, err)
		missing := emptyDocs[artifact.PhaseIngest]
		require.NotNil(t, missing)
		assert.False(t, missing.Exists())
		assert.Empty(t, missing.Fields())
	})

	t.Run("nil document", func(t *testing.T) {
		var doc *artifact.Document
		assert.False(t, doc.Exists())
		assert.Empty(t, doc.Fields())
	})
}

func TestDocumentSections(t *testing.T) {
	const body = "Intro text.\n\n" +
		"# Plan title\n\n" +
		"Title text.\n\n" +
		"## Same\n\n" +
		"First.\n\n" +
		"## Same\n\n" +
		"Second.\n\n" +
		"```text\n## Inside fence\ncode line\n```\n\n" +
		"After fence.\n"

	t.Run("sections in file order", func(t *testing.T) {
		dir := t.TempDir()
		content := "---\ntask_id: task\nphase: plan\n---\n\n" + body
		require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(content), 0o644))
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)

		sections := docs[artifact.PhasePlan].Sections()

		assert.Equal(t, []artifact.TextSection{
			{Heading: "", Text: "Intro text."},
			{Heading: "Plan title", Text: "Title text."},
			{Heading: "Same", Text: "First."},
			{Heading: "Same", Text: "Second.\n\n```text\n## Inside fence\ncode line\n```\n\nAfter fence."},
		}, sections)
	})

	t.Run("empty text above the first heading is omitted", func(t *testing.T) {
		dir := t.TempDir()
		content := "---\ntask_id: task\nphase: plan\n---\n\n# Title\n\nText.\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(content), 0o644))
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)

		sections := docs[artifact.PhasePlan].Sections()

		assert.Equal(t, []artifact.TextSection{{Heading: "Title", Text: "Text."}}, sections)
	})
}
