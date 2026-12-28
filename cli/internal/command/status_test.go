package command_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const wantFinishedStatus = `Task: finished-task

PHASE      VERSION  STATE
ingest     1        done
research   1        done
plan       1        done
implement  1        done
verify     1        done
pr         -        not started

Next:   needs you: review the change, then run pear-pr
Reason: verify gave GO, and there is no pull request
`

func TestStatusPrintsPhasesNextActionAndReason(t *testing.T) {
	setupTaskRepo(t)

	stdout, stderr, err := run(t, "status", "finished-task")

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, wantFinishedStatus, stdout)
}

func TestStatusReportsCommitsAfterVerification(t *testing.T) {
	root, commit := setupTaskRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, "change.txt"), []byte("two\n"), 0o644))
	runGit(t, root, "add", "change.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "second")
	newCommit := runGit(t, root, "rev-parse", "HEAD")

	stdout, stderr, err := run(t, "status", "finished-task")

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "verify     1        out of date")
	assert.Contains(t, stdout, "Next:   needs you: review the new commits, then run pear-verify")
	assert.Contains(t, stdout, "Reason: the branch feat/finished-task is at "+newCommit[:7]+", but verify checked "+commit)
}

func TestStatusReportsInvalidArtifact(t *testing.T) {
	root, _ := setupTaskRepo(t)
	ingestPath := filepath.Join(root, ".agents", "work", "finished-task", "ingest.md")
	data, err := os.ReadFile(ingestPath)
	require.NoError(t, err)
	modified := strings.Replace(string(data), "gate: pass                   # pass | block", "gate: maybe", 1)
	require.NotEqual(t, string(data), modified)
	require.NoError(t, os.WriteFile(ingestPath, []byte(modified), 0o644))

	stdout, stderr, err := run(t, "status", "finished-task")

	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "ingest.md")
	assert.Contains(t, stderr, `"gate"`)
}

func TestStatusChangesNothingOnDisk(t *testing.T) {
	root, _ := setupTaskRepo(t)
	before := snapshot(t, root)

	_, _, err := run(t, "status", "finished-task")
	require.NoError(t, err)

	after := snapshot(t, root)
	assert.Equal(t, before, after)
}

func TestStatusRejectsInvalidArguments(t *testing.T) {
	t.Run("no argument", func(t *testing.T) {
		stdout, stderr, err := run(t, "status")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "accepts 1 arg(s), received 0")
	})

	t.Run("task ID that leaves the work folder", func(t *testing.T) {
		setupTaskRepo(t)

		stdout, stderr, err := run(t, "status", "../other")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "../other")
	})
}

// setupTaskRepo creates a git repo in a temp folder, changes into it, and adds the task fixture without pr.md.
func setupTaskRepo(t *testing.T) (root, commit string) {
	t.Helper()

	root = t.TempDir()
	runGit(t, root, "init", "-b", "feat/finished-task")
	require.NoError(t, os.WriteFile(filepath.Join(root, "file.txt"), []byte("one\n"), 0o644))
	runGit(t, root, "add", "file.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "initial")
	commit = runGit(t, root, "rev-parse", "HEAD")

	workDir := filepath.Join(root, ".agents", "work")
	require.NoError(t, os.MkdirAll(workDir, 0o755))
	taskDir := filepath.Join(workDir, "finished-task")
	src := filepath.Join("..", "artifact", "testdata", "finished-task")
	require.NoError(t, os.CopyFS(taskDir, os.DirFS(src)))
	require.NoError(t, os.Remove(filepath.Join(taskDir, "pr.md")))

	verifyPath := filepath.Join(taskDir, "verify.md")
	data, err := os.ReadFile(verifyPath)
	require.NoError(t, err)
	replaced := strings.Replace(string(data), "f7a8b9c", commit, 1)
	require.NotEqual(t, string(data), replaced)
	require.NoError(t, os.WriteFile(verifyPath, []byte(replaced), 0o644))

	t.Chdir(root)
	return root, commit
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

type fileState struct {
	mode    os.FileMode
	modTime time.Time
	content string
}

func snapshot(t *testing.T, root string) map[string]fileState {
	t.Helper()

	states := map[string]fileState{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		state := fileState{mode: info.Mode(), modTime: info.ModTime()}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			state.content = string(data)
		}
		states[rel] = state
		return nil
	})
	require.NoError(t, err)
	return states
}
