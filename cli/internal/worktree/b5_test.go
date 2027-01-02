package worktree

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func writeTaskSession(t *testing.T, taskDir string) {
	t.Helper()
	logPath := filepath.Join(taskDir, "logs", "plan-20270101T000000.000Z.jsonl")
	require.NoError(t, runstate.WriteSession(runstate.SessionPath(logPath), runstate.Session{
		Phase: "plan", StartedAt: time.Now().Add(-time.Hour).UTC(),
	}))
}

func TestEnsureKeepsStartAcrossFailuresAfterSession(t *testing.T) {
	root, taskDir, base := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := context.Background()
	folder, err := Ensure(ctx, Options{Root: root, Dir: taskDir, TaskID: "M9"})
	require.NoError(t, err)
	info, _, err := Read(taskDir)
	require.NoError(t, err)
	require.Equal(t, "main-cli", info.StartBranch)
	require.Equal(t, base, info.StartCommit)
	writeTaskSession(t, taskDir)

	runGit(t, root, "checkout", "-b", "other")
	otherHead := commitFile(t, root, "other.txt", "other\n")
	require.NoError(t, os.RemoveAll(folder))
	require.NotEqual(t, base, otherHead)
	failSetup := config.Worktree{Setup: []string{"false"}}
	for range 2 {
		_, err := Ensure(ctx, Options{
			Root: root, Dir: taskDir, TaskID: "M9", Worktree: failSetup,
		})
		require.Error(t, err)
		info, ok, readErr := Read(taskDir)
		require.NoError(t, readErr)
		require.True(t, ok)
		assert.Equal(t, "main-cli", info.StartBranch)
		assert.Equal(t, base, info.StartCommit)
		assert.True(t, info.ReadyAt.IsZero())
	}

	folder, err = Ensure(ctx, Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	info, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "main-cli", info.StartBranch)
	assert.Equal(t, base, info.StartCommit)
	assert.False(t, info.ReadyAt.IsZero())
	assert.Equal(t, base, runGit(t, folder, "rev-parse", "HEAD"))
}

func TestEnsureStartsFreshWithoutSessions(t *testing.T) {
	root, taskDir, base := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := context.Background()
	_, err := Ensure(ctx, Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Setup: []string{"false"}},
	})
	require.Error(t, err)
	info, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "main-cli", info.StartBranch)
	assert.Equal(t, base, info.StartCommit)
	assert.True(t, info.ReadyAt.IsZero())

	runGit(t, root, "checkout", "-b", "other")
	otherHead := commitFile(t, root, "other.txt", "other\n")
	require.NotEqual(t, base, otherHead)
	folder, err := Ensure(ctx, Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	info, ok, err = Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "other", info.StartBranch)
	assert.Equal(t, otherHead, info.StartCommit)
	assert.False(t, info.ReadyAt.IsZero())
	assert.Equal(t, otherHead, runGit(t, folder, "rev-parse", "HEAD"))
}
