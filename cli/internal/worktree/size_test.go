package worktree

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatSize(t *testing.T) {
	cases := []struct {
		bytes int64
		want  string
	}{
		{bytes: 0, want: "0 B"},
		{bytes: 512, want: "512 B"},
		{bytes: 512 * 1024, want: "512 KB"},
		{bytes: 312 * 1024 * 1024, want: "312 MB"},
		{bytes: 14 * 1024 * 1024 * 1024 / 10, want: "1.4 GB"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, FormatSize(tc.bytes))
	}
}

func TestSizeDoesNotFollowLinks(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), []byte("hello"), 0o644))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "big"), make([]byte, 1024*1024), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))

	size, err := Size(dir)
	require.NoError(t, err)
	assert.Greater(t, size, int64(0))
	assert.Less(t, size, int64(1024*1024))

	t.Run("missing folder", func(t *testing.T) {
		size, err := Size(filepath.Join(t.TempDir(), "gone"))
		require.NoError(t, err)
		assert.Zero(t, size)
	})
}
