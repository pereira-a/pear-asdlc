package artifact_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestNewFrontmatter(t *testing.T) {
	data := []byte("---\n" +
		"task_id: task\n" +
		"phase: plan\n" +
		"labels:\n" +
		"  - one\n" +
		"  - two\n" +
		"---\n" +
		"\n" +
		"# Plan\n\nBody text.\n")

	fm, err := artifact.NewFrontmatter(data)
	require.NoError(t, err)

	assert.Equal(t, "task", fm.Values["task_id"].Value)
	assert.Equal(t, "plan", fm.Values["phase"].Value)
	assert.Equal(t, []artifact.Field{
		{Name: "task_id", Value: "task"},
		{Name: "phase", Value: "plan"},
		{Name: "labels", Value: "one, two"},
	}, fm.Order)
	assert.Equal(t, 1, fm.Lines["task_id"])
	assert.Equal(t, 2, fm.Lines["phase"])
	assert.Equal(t, 3, fm.Lines["labels"])
	assert.Equal(t, "\n# Plan\n\nBody text.\n", string(fm.Body))
}

func TestNewFrontmatterErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "no opening delimiter",
			content: "task_id: task\n---\n",
			wantErr: `no frontmatter between two "---" lines`,
		},
		{
			name:    "no closing delimiter",
			content: "---\ntask_id: task\n",
			wantErr: `no frontmatter between two "---" lines`,
		},
		{
			name:    "invalid yaml",
			content: "---\ntags: [open\n---\n",
			wantErr: "read frontmatter: ",
		},
		{
			name:    "duplicate key",
			content: "---\nphase: plan\nphase: verify\n---\n",
			wantErr: "read frontmatter: ",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := artifact.NewFrontmatter([]byte(tc.content))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestFrontmatterUpdate(t *testing.T) {
	t.Run("changes only the field line", func(t *testing.T) {
		data := []byte("---\n" +
			"task_id: task\n" +
			"review: pending              # pending | approved\n" +
			"other: value\n" +
			"---\n\n" +
			"# Plan\n\nreview: body text\n")
		fm, err := artifact.NewFrontmatter(data)
		require.NoError(t, err)

		got, err := fm.Update([]artifact.Field{{Name: "review", Value: "approved"}}, false)

		require.NoError(t, err)
		want := "---\n" +
			"task_id: task\n" +
			"review: approved\n" +
			"other: value\n" +
			"---\n\n" +
			"# Plan\n\nreview: body text\n"
		assert.Equal(t, want, string(got))
	})

	t.Run("inserts a missing field before the closing delimiter", func(t *testing.T) {
		data := []byte("---\ntask_id: task\n---\nbody\n")
		fm, err := artifact.NewFrontmatter(data)
		require.NoError(t, err)

		got, err := fm.Update([]artifact.Field{{Name: "approval", Value: "sha256:abc"}}, true)

		require.NoError(t, err)
		assert.Equal(t, "---\ntask_id: task\napproval: sha256:abc\n---\nbody\n", string(got))
	})

	t.Run("missing field is an error when insertion is off", func(t *testing.T) {
		fm, err := artifact.NewFrontmatter([]byte("---\ntask_id: task\n---\n"))
		require.NoError(t, err)

		_, err = fm.Update([]artifact.Field{{Name: "review", Value: "approved"}}, false)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "review")
		assert.Contains(t, err.Error(), "missing field")
	})

	t.Run("empty value writes the bare key", func(t *testing.T) {
		fm, err := artifact.NewFrontmatter([]byte("---\napproval: sha256:abc\n---\n"))
		require.NoError(t, err)

		got, err := fm.Update([]artifact.Field{{Name: "approval", Value: ""}}, false)

		require.NoError(t, err)
		assert.Equal(t, "---\napproval:\n---\n", string(got))
	})
}
