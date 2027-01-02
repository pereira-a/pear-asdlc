package run

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func runGitEnv(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func setupSessionRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runGitEnv(t, root, nil, "init", "-b", "main")
	runGitEnv(t, root, nil, "config", "user.name", "Test")
	runGitEnv(t, root, nil, "config", "user.email", "test@example.com")
	runGitEnv(t, root, nil, "config", "commit.gpgsign", "false")
	return root
}

func agentCommit(t *testing.T, root, file, content, message string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(root, file), []byte(content), 0o644))
	runGitEnv(t, root, nil, "add", file)
	runGitEnv(t, root, []string{"GIT_REFLOG_ACTION=pear-agent"}, "commit", "-m", message)
	return runGitEnv(t, root, nil, "rev-parse", "HEAD")
}

func TestCompleteInterruptedWritesOnlyCommits(t *testing.T) {
	root := setupSessionRepo(t)
	taskDir := filepath.Join(root, ".agents", "work", "task-one")
	require.NoError(t, os.MkdirAll(taskDir, 0o755))
	started := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	sessionPath := filepath.Join(taskDir, "logs", "implement-20270102T090000.000Z.json")
	record := runstate.Session{
		Phase: "implement", Why: "first_run", Model: "model",
		StartedAt:    started,
		Fingerprints: map[string]string{"plan.md": "sha256:x"},
	}
	require.NoError(t, runstate.WriteSession(sessionPath, record))
	livePath := filepath.Join(taskDir, "logs", "implement-20270102T090000.000Z.live.json")
	require.NoError(t, os.WriteFile(livePath, []byte("running\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o755))
	hash := agentCommit(t, root, "src/a.txt", "one", "feat: one")

	require.NoError(t, CompleteInterrupted(context.Background(), root, taskDir))
	_, err := os.Stat(livePath)
	assert.ErrorIs(t, err, os.ErrNotExist)

	got, ok, err := runstate.ReadSession(sessionPath)
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, got.Commits, 1)
	assert.Equal(t, hash, got.Commits[0].Hash)
	assert.True(t, got.Commits[0].Agent)
	assert.True(t, got.EndedAt.IsZero())
	assert.Empty(t, got.Result)
	assert.Equal(t, record.Why, got.Why)
	assert.Equal(t, record.Fingerprints, got.Fingerprints)

	t.Run("does not touch a session with an end", func(t *testing.T) {
		endedPath := filepath.Join(taskDir, "logs", "plan-1.json")
		ended := record
		ended.Phase = "plan"
		ended.EndedAt = started.Add(time.Second)
		ended.Result = runstate.SessionFinished
		require.NoError(t, runstate.WriteSession(endedPath, ended))
		before, err := os.ReadFile(endedPath)
		require.NoError(t, err)

		require.NoError(t, CompleteInterrupted(context.Background(), root, taskDir))

		after, err := os.ReadFile(endedPath)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("does not touch a session that already has commits", func(t *testing.T) {
		donePath := filepath.Join(taskDir, "logs", "research-1.json")
		done := record
		done.Phase = "research"
		done.Commits = []runstate.SessionCommit{}
		require.NoError(t, runstate.WriteSession(donePath, done))
		doneLive := filepath.Join(taskDir, "logs", "research-1.live.json")
		require.NoError(t, os.WriteFile(doneLive, []byte("running\n"), 0o644))
		before, err := os.ReadFile(donePath)
		require.NoError(t, err)

		require.NoError(t, CompleteInterrupted(context.Background(), root, taskDir))

		after, err := os.ReadFile(donePath)
		require.NoError(t, err)
		assert.Equal(t, before, after)
		_, err = os.Stat(doneLive)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestWorkCompletesInterruptedSessions(t *testing.T) {
	root := setupSessionRepo(t)
	taskDir := filepath.Join(root, ".agents", "work", "task-one")
	require.NoError(t, os.MkdirAll(taskDir, 0o755))
	started := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	sessionPath := filepath.Join(taskDir, "logs", "implement-1.json")
	require.NoError(t, runstate.WriteSession(sessionPath, runstate.Session{
		Phase: "implement", Why: "first_run", Model: "model", StartedAt: started,
		Fingerprints: map[string]string{},
	}))
	hash := agentCommit(t, root, "a.txt", "one", "feat: one")
	r := &Runner{Root: root, Dir: taskDir, TaskID: "task-one"}

	require.NoError(t, r.work(context.Background(), func(context.Context) error { return nil }))

	got, ok, err := runstate.ReadSession(sessionPath)
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, got.Commits, 1)
	assert.Equal(t, hash, got.Commits[0].Hash)
	assert.True(t, got.EndedAt.IsZero())
}
