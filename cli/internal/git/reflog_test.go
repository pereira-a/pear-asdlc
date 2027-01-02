package git_test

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

	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

func setupReflogRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, nil, "init", "-b", "main")
	gitRun(t, dir, nil, "config", "user.email", "test@example.com")
	gitRun(t, dir, nil, "config", "user.name", "Test")
	return dir
}

func gitRun(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func commitReflogFile(t *testing.T, dir, name, content, message string, agent bool) string {
	t.Helper()
	require.NoError(t, os.WriteFile(dir+"/"+name, []byte(content), 0o644))
	gitRun(t, dir, nil, "add", name)
	var env []string
	if agent {
		env = append(env, "GIT_REFLOG_ACTION=pear-agent")
	}
	gitRun(t, dir, env, "commit", "-m", message)
	return gitRun(t, dir, nil, "rev-parse", "HEAD")
}

func TestReflogCommitsAndMark(t *testing.T) {
	dir := setupReflogRepo(t)
	start := time.Now().Add(-time.Second).UTC()
	first := commitReflogFile(t, dir, "a.txt", "one", "initial: one", true)
	human := commitReflogFile(t, dir, "a.txt", "two", "human work", false)
	multiline := commitReflogFile(t, dir, "b.txt", "three", "line one\nline two\n\nbody", true)
	// An amend by the agent makes a new commit.
	require.NoError(t, os.WriteFile(dir+"/b.txt", []byte("four"), 0o644))
	gitRun(t, dir, nil, "add", "b.txt")
	gitRun(t, dir, []string{"GIT_REFLOG_ACTION=pear-agent"}, "commit", "--amend", "-m", "amended: subject")
	amended := gitRun(t, dir, nil, "rev-parse", "HEAD")
	// A checkout by the agent is not a commit.
	gitRun(t, dir, []string{"GIT_REFLOG_ACTION=pear-agent"}, "checkout", first)
	// A merge by the agent is a commit.
	gitRun(t, dir, []string{"GIT_REFLOG_ACTION=pear-agent"}, "merge", "--no-ff", "-m", "Merge branch work", human)
	merge := gitRun(t, dir, nil, "rev-parse", "HEAD")
	doubleSpace := commitReflogFile(t, dir, "c.txt", "five", "feat: two  spaces", true)
	humanDoubleSpace := commitReflogFile(t, dir, "d.txt", "six", "human  two  spaces", false)
	tab := commitReflogFile(t, dir, "e.txt", "seven", "feat:\ttab", true)
	end := time.Now().Add(time.Second).UTC()

	got, exists, err := git.Reflog(context.Background(), dir, "HEAD", start, end)

	require.NoError(t, err)
	require.True(t, exists)
	byHash := map[string]git.ReflogCommit{}
	var hashes []string
	for _, c := range got {
		byHash[c.Hash] = c
		hashes = append(hashes, c.Hash)
	}
	assert.Equal(t, []string{first, human, multiline, amended, merge, doubleSpace, humanDoubleSpace, tab}, hashes)
	assert.True(t, byHash[first].Agent)
	assert.False(t, byHash[human].Agent)
	assert.True(t, byHash[multiline].Agent)
	assert.True(t, byHash[amended].Agent)
	assert.True(t, byHash[merge].Agent)
	assert.True(t, byHash[doubleSpace].Agent)
	assert.False(t, byHash[humanDoubleSpace].Agent)
	assert.True(t, byHash[tab].Agent)

	t.Run("time range excludes entries outside it", func(t *testing.T) {
		future := time.Now().Add(time.Minute).UTC()
		got, exists, err := git.Reflog(context.Background(), dir, "HEAD", future, future.Add(time.Second))
		require.NoError(t, err)
		require.True(t, exists)
		assert.Empty(t, got)
	})

	t.Run("branch ref has a reflog too", func(t *testing.T) {
		got, exists, err := git.Reflog(context.Background(), dir, "refs/heads/main", start, end)
		require.NoError(t, err)
		require.True(t, exists)
		assert.Len(t, got, 4)
	})
}

func TestReflogWithoutLog(t *testing.T) {
	t.Run("repository without a commit", func(t *testing.T) {
		dir := setupReflogRepo(t)
		got, exists, err := git.Reflog(context.Background(), dir, "HEAD", time.Now().Add(-time.Second), time.Now())
		require.NoError(t, err)
		assert.False(t, exists)
		assert.Nil(t, got)
	})

	t.Run("reflog off", func(t *testing.T) {
		dir := setupReflogRepo(t)
		gitRun(t, dir, nil, "config", "core.logAllRefUpdates", "false")
		commitReflogFile(t, dir, "a.txt", "one", "one", false)

		got, exists, err := git.Reflog(context.Background(), dir, "HEAD", time.Now().Add(-time.Second), time.Now().Add(time.Second))

		require.NoError(t, err)
		assert.False(t, exists)
		assert.Nil(t, got)
	})
}

func TestReflogActionDoesNotChangeTheCommitObject(t *testing.T) {
	commitIn := func(t *testing.T, withMark bool) string {
		dir := setupReflogRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644))
		gitRun(t, dir, nil, "add", "a.txt")
		env := []string{
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
			"GIT_AUTHOR_DATE=1700000000 +0000", "GIT_COMMITTER_DATE=1700000000 +0000",
		}
		if withMark {
			env = append(env, "GIT_REFLOG_ACTION=pear-agent")
		}
		gitRun(t, dir, env, "commit", "-m", "feat: same message")
		return gitRun(t, dir, nil, "cat-file", "-p", "HEAD")
	}

	withPear := commitIn(t, true)
	withoutPear := commitIn(t, false)

	assert.Equal(t, withoutPear, withPear)
}
