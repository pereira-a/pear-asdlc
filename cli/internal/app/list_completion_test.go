package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func listAgentCommit(t *testing.T, root string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644))
	runGit(t, root, "add", "a.txt")
	cmd := exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "feat: one")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_REFLOG_ACTION=pear-agent")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return runGit(t, root, "rev-parse", "HEAD")
}

func TestTaskListReaderCompletesInterruptedSession(t *testing.T) {
	root := listRepo(t)
	dir := listWrite(t, root, "task-one", map[string]string{
		"ingest.md": listIngest("task-one", "Task"),
	})
	started := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	writeRunState(t, dir, runstate.State{Phase: "implement", StartedAt: started})
	sessionPath := filepath.Join(dir, "logs", "implement-1.json")
	require.NoError(t, runstate.WriteSession(sessionPath, runstate.Session{
		Phase: "implement", Why: "first_run", Model: "model", StartedAt: started,
		Fingerprints: map[string]string{},
	}))
	hash := listAgentCommit(t, root)
	lst := app.NewTaskList(root)

	got, err := lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, app.GroupReady, listOnly(t, got, "task-one").Group)

	session, ok, err := runstate.ReadSession(sessionPath)
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, session.Commits, 1)
	assert.Equal(t, hash, session.Commits[0].Hash)
	assert.True(t, session.Commits[0].Agent)
	assert.True(t, session.EndedAt.IsZero())
	assert.Empty(t, session.Result)

	before, err := os.Stat(sessionPath)
	require.NoError(t, err)
	time.Sleep(10 * time.Millisecond)
	_, err = lst.Read(context.Background())
	require.NoError(t, err)
	after, err := os.Stat(sessionPath)
	require.NoError(t, err)
	assert.True(t, after.ModTime().Equal(before.ModTime()), "the session file is not written again for the same start")
}
