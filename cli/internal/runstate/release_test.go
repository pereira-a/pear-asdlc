package runstate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseReportsAnUnlockError(t *testing.T) {
	path := filepath.Join(t.TempDir(), LockFile)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	require.NoError(t, err)
	lock := &Lock{file: file}
	require.NoError(t, file.Close())

	err = lock.Release()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unlock run.lock")
	assert.Nil(t, lock.File())
}
