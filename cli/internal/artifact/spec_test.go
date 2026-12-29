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
		{
			name: "status changed",
			spec: "---\nstatus: open\n---\nthe spec\n", hasSpec: true,
			link: "---\nstatus: in-progress\n---\nthe spec\n", hasLink: true,
			want: false,
		},
		{
			name: "dateModified changed",
			spec: "---\ndateModified: 2026-12-29\n---\nthe spec\n", hasSpec: true,
			link: "---\ndateModified: 2026-12-30\n---\nthe spec\n", hasLink: true,
			want: false,
		},
		{
			name: "completedDate changed",
			spec: "---\ncompletedDate: 2026-12-29\n---\nthe spec\n", hasSpec: true,
			link: "---\ncompletedDate: 2026-12-30\n---\nthe spec\n", hasLink: true,
			want: false,
		},
		{
			name: "all three ignored fields changed",
			spec: "---\nstatus: open\ndateModified: 2026-12-29\ncompletedDate: 2026-12-29\n---\nthe spec\n", hasSpec: true,
			link: "---\nstatus: done\ndateModified: 2026-12-30\ncompletedDate: 2026-12-30\n---\nthe spec\n", hasLink: true,
			want: false,
		},
		{
			name: "completedDate added",
			spec: "---\nstatus: open\n---\nthe spec\n", hasSpec: true,
			link: "---\nstatus: open\ncompletedDate: 2026-12-30\n---\nthe spec\n", hasLink: true,
			want: false,
		},
		{
			name: "ignored field with a list value changed",
			spec: "---\nstatus:\n  - open\n---\nthe spec\n", hasSpec: true,
			link: "---\nstatus:\n  - closed\n---\nthe spec\n", hasLink: true,
			want: false,
		},
		{
			name: "CRLF line ends with status changed",
			spec: "---\r\nstatus: open\r\n---\r\nthe spec\r\n", hasSpec: true,
			link: "---\r\nstatus: in-progress\r\n---\r\nthe spec\r\n", hasLink: true,
			want: false,
		},
		{
			name: "body changed",
			spec: "---\nstatus: open\n---\nthe spec\n", hasSpec: true,
			link: "---\nstatus: open\n---\nother spec\n", hasLink: true,
			want: true,
		},
		{
			name: "description changed",
			spec: "---\nstatus: open\ndescription: one\n---\nthe spec\n", hasSpec: true,
			link: "---\nstatus: open\ndescription: two\n---\nthe spec\n", hasLink: true,
			want: true,
		},
		{
			name: "nested status changed",
			spec: "---\nmeta:\n  status: open\n---\nthe spec\n", hasSpec: true,
			link: "---\nmeta:\n  status: closed\n---\nthe spec\n", hasLink: true,
			want: true,
		},
		{
			name: "status line in body changed",
			spec: "---\nstatus: open\n---\nstatus: one\n", hasSpec: true,
			link: "---\nstatus: open\n---\nstatus: two\n", hasLink: true,
			want: true,
		},
		{
			name: "status changed in a block without an end line",
			spec: "---\nstatus: open\nthe spec\n", hasSpec: true,
			link: "---\nstatus: closed\nthe spec\n", hasLink: true,
			want: true,
		},
		{
			name: "status changed in a block with invalid YAML",
			spec: "---\ntags: [open\nstatus: open\n---\nthe spec\n", hasSpec: true,
			link: "---\ntags: [open\nstatus: closed\n---\nthe spec\n", hasLink: true,
			want: true,
		},
		{
			name: "status line changed in text without frontmatter",
			spec: "status: open\nthe spec\n", hasSpec: true,
			link: "status: closed\nthe spec\n", hasLink: true,
			want: true,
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
