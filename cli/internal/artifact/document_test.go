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

}

func TestSubmittedDescription(t *testing.T) {
	const body = "## Description (as submitted)\n\n" +
		"The intro.\n\n" +
		"# Top\n\n" +
		"Top text.\n\n" +
		"## Changes ##\n\n" +
		"- One.\n\n" +
		"## Changelog\n\n" +
		"Initial.\n"
	dir := t.TempDir()
	content := "---\ntask_id: task\nphase: pr\n---\n\n" + body
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pr.md"), []byte(content), 0o644))
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)

	got, ok := docs[artifact.PhasePR].SubmittedDescription()

	require.True(t, ok)
	assert.Equal(t, "The intro.\n\n# Top\n\nTop text.\n\n## Changes ##\n\n- One.", got)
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

	cases := []struct {
		name    string
		content string
		want    []artifact.TextSection
	}{
		{
			name:    "sections in file order",
			content: "---\ntask_id: task\nphase: plan\n---\n\n" + body,
			want: []artifact.TextSection{
				{Heading: "", Text: "Intro text."},
				{Heading: "Plan title", Text: "Title text."},
				{Heading: "Same", Text: "First."},
				{Heading: "Same", Text: "Second.\n\n```text\n## Inside fence\ncode line\n```\n\nAfter fence."},
			},
		},
		{
			name:    "empty text above the first heading is omitted",
			content: "---\ntask_id: task\nphase: plan\n---\n\n# Title\n\nText.\n",
			want:    []artifact.TextSection{{Heading: "Title", Text: "Text."}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(tc.content), 0o644))
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)

			assert.Equal(t, tc.want, docs[artifact.PhasePlan].Sections())
		})
	}
}

func TestDocumentTitle(t *testing.T) {
	cases := []struct {
		name    string
		exists  bool
		content string
		want    string
	}{
		{
			name:    "task_title with a value",
			exists:  true,
			content: "---\ntask_id: task\nphase: ingest\ntask_title: \"Add a retry\"\n---\n\n# Ingest: task Add a retry\n",
			want:    "Add a retry",
		},
		{
			name:    "empty task_title",
			exists:  true,
			content: "---\ntask_id: task\nphase: ingest\ntask_title:\n---\n",
			want:    "",
		},
		{
			name:    "no task_title field",
			exists:  true,
			content: "---\ntask_id: task\nphase: ingest\n---\n\n# Ingest: task Add a retry\n",
			want:    "",
		},
		{
			name:   "no file",
			exists: false,
			want:   "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.exists {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(tc.content), 0o644))
			}
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)

			assert.Equal(t, tc.want, docs[artifact.PhaseIngest].Title())
		})
	}
}

func TestDocumentCount(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
		wantErr bool
	}{
		{
			name:    "number",
			content: "---\ntask_id: task\nphase: plan\ncount: 4\n---\n",
			want:    4,
		},
		{
			name:    "zero",
			content: "---\ntask_id: task\nphase: plan\ncount: 0\n---\n",
			want:    0,
		},
		{
			name:    "no field",
			content: "---\ntask_id: task\nphase: plan\n---\n",
			want:    0,
		},
		{
			name:    "empty field",
			content: "---\ntask_id: task\nphase: plan\ncount:\n---\n",
			wantErr: true,
		},
		{
			name:    "text",
			content: "---\ntask_id: task\nphase: plan\ncount: many\n---\n",
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(tc.content), 0o644))
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)

			got, err := docs[artifact.PhasePlan].Count("count")

			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "plan.md")
				assert.Contains(t, err.Error(), "count")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestDocumentBody(t *testing.T) {
	t.Run("document with frontmatter", func(t *testing.T) {
		dir := t.TempDir()
		content := "---\ntask_id: task\nphase: plan\n---\n\n# Plan\n\nText.\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(content), 0o644))
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)

		doc := docs[artifact.PhasePlan]
		require.NotNil(t, doc)
		assert.Equal(t, artifact.PhasePlan, doc.Phase())
		assert.Equal(t, "\n# Plan\n\nText.\n", doc.Body())
	})

	t.Run("file that does not exist", func(t *testing.T) {
		docs, err := artifact.ReadDocuments(t.TempDir())
		require.NoError(t, err)

		doc := docs[artifact.PhaseVerify]
		require.NotNil(t, doc)
		assert.Equal(t, artifact.PhaseVerify, doc.Phase())
		assert.Empty(t, doc.Body())
	})
}
