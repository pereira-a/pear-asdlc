package run

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestWorkTreatsUnreadableRecordAsMissing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a file with mode 000")
	}
	dir := t.TempDir()
	path := runstate.StatePath(dir)
	require.NoError(t, os.WriteFile(path, []byte(`{"phase":"plan"}`), 0o644))
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	r := &Runner{Dir: dir, TaskID: "M19"}
	require.NoError(t, r.work(context.Background(), func(context.Context) error { return nil }))

	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}
