package artifact_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestSpecChanged(t *testing.T) {
	cases := []struct {
		name    string
		spec    string
		hasSpec bool
		link    string
		hasLink bool
		want    bool
		wantErr string
	}{
		{
			name: "same content",
			spec: "the spec\n", hasSpec: true,
			link: "the spec\n", hasLink: true,
			want: false,
		},
		{
			name: "different content",
			spec: "the spec\n", hasSpec: true,
			link: "other\n", hasLink: true,
			want: true,
		},
		{
			name: "no spec.md",
			link: "the spec\n", hasLink: true,
			want: true,
		},
		{
			name: "no file at the link",
			spec: "the spec\n", hasSpec: true,
			wantErr: "link.md",
		},
		{
			name: "empty file at the link",
			spec: "the spec\n", hasSpec: true,
			link: "", hasLink: true,
			wantErr: "empty",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.hasSpec {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "spec.md"), []byte(tc.spec), 0o644))
			}
			link := filepath.Join(t.TempDir(), "link.md")
			if tc.hasLink {
				require.NoError(t, os.WriteFile(link, []byte(tc.link), 0o644))
			}

			got, err := artifact.SpecChanged(dir, link)

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
