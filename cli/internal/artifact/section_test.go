package artifact_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestSection(t *testing.T) {
	data := []byte("# Plan\n\n" +
		"## Summary\n\nThe summary.\n\n" +
		"## Approach\n\nFirst paragraph.\n\nSecond paragraph.\n\n" +
		"## Fenced\n\n```\n## Example\n```\n\nafter\n\n" +
		"## Last\n\nlast text\n")

	cases := []struct {
		name    string
		heading string
		want    string
	}{
		{name: "middle section", heading: "Approach", want: "First paragraph.\n\nSecond paragraph."},
		{name: "heading in a fence", heading: "Fenced", want: "```\n## Example\n```\n\nafter"},
		{name: "last section", heading: "Last", want: "last text"},
		{name: "missing section", heading: "Missing", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, artifact.Section(data, tc.heading))
		})
	}

	headingCases := []struct {
		name    string
		content string
		heading string
		want    string
	}{
		{
			name:    "trailing space after heading",
			content: "# Plan\n\n## Summary \n\nThe summary.\n\n## Next\n\nOther.",
			heading: "Summary",
			want:    "The summary.",
		},
		{
			name:    "two spaces after hashes",
			content: "# Plan\n\n##  Summary\n\nThe summary.\n\n## Next\n\nOther.",
			heading: "Summary",
			want:    "The summary.",
		},
		{
			name:    "level one heading ends the section",
			content: "# Plan\n\n## Summary\n\nFirst.\n\n# Other\n\nSecond.",
			heading: "Summary",
			want:    "First.",
		},
	}

	for _, tc := range headingCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, artifact.Section([]byte(tc.content), tc.heading))
		})
	}
}

func TestDocumentTextHeadings(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "trailing space after heading",
			content: "---\ntask_id: task\nphase: plan\n---\n\n## Summary \n\nThe summary.\n\n## Next\n\nOther.\n",
			want:    "The summary.",
		},
		{
			name:    "two spaces after hashes",
			content: "---\ntask_id: task\nphase: plan\n---\n\n##  Summary\n\nThe summary.\n\n## Next\n\nOther.\n",
			want:    "The summary.",
		},
		{
			name:    "level one heading ends the section",
			content: "---\ntask_id: task\nphase: plan\n---\n\n## Summary\n\nFirst.\n\n# Other\n\nSecond.\n",
			want:    "First.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(tc.content), 0o644))
			docs, err := artifact.ReadDocuments(dir)
			require.NoError(t, err)

			text, problem := docs[artifact.PhasePlan].Text("Summary")

			assert.Equal(t, "", problem)
			assert.Equal(t, tc.want, text)
		})
	}
}
