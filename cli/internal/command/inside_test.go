package command_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// prepareInsideTask creates a repository with a task that has a ready worktree.
func prepareInsideTask(t *testing.T) (root, taskDir string, info worktree.Info) {
	t.Helper()
	root = setupRunRepo(t)
	commitRunFile(t, root, "base.txt", "one")
	specPath := writeSpec(t)
	taskDir = runTaskDir(root)
	writeArtifact(t, filepath.Join(taskDir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(taskDir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(taskDir, "research.md"), researchDone(runTaskID, 1))
	newFakePi(t, settledEvents+writeScript(filepath.Join(taskDir, "plan.md"), planPending(runTaskID, 1, 1)))
	p := startPearProcess(t, "", "q\n", "run", runTaskID, specPath)
	_ = p.wait(t, 20*time.Second)
	var ok bool
	info, ok, err := worktree.Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotEmpty(t, info.Path)
	return root, taskDir, info
}

func addSecondTask(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, ".agents", "work", "second")
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestFor("second"))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchFor("second"))
}

func statusOutput(t *testing.T, cwd, id string) (string, string, error) {
	t.Helper()
	p := startPearProcess(t, cwd, "", "status", id)
	err := p.wait(t, 10*time.Second)
	return p.out.String(), p.errOut.String(), err
}

func TestPearInsideWorktreeFindsCheckout(t *testing.T) {
	t.Run("status of a task only the checkout has, and from a subfolder", func(t *testing.T) {
		root, _, info := prepareInsideTask(t)
		addSecondTask(t, root)

		out, stderr, err := statusOutput(t, info.Path, "second")
		require.NoError(t, err, stderr)
		assert.Contains(t, out, "Task: second")

		sub := filepath.Join(info.Path, "pkg", "deep")
		require.NoError(t, os.MkdirAll(sub, 0o755))
		out, stderr, err = statusOutput(t, sub, "second")
		require.NoError(t, err, stderr)
		assert.Contains(t, out, "Task: second")
	})

	t.Run("new task folder is made in the checkout", func(t *testing.T) {
		root, _, info := prepareInsideTask(t)
		newSpec := writeSpec(t)
		newFakePi(t)

		p := startPearProcess(t, info.Path, "", "run", "task-three", newSpec)
		_ = p.wait(t, 10*time.Second)

		assert.DirExists(t, filepath.Join(root, ".agents", "work", "task-three"))
		assert.NoDirExists(t, filepath.Join(info.Path, ".agents", "work", "task-three"))
	})
}

func TestPearInsideWorktreeWithLinkedDataFolder(t *testing.T) {
	realData := t.TempDir()
	dataLink := filepath.Join(t.TempDir(), "data-link")
	require.NoError(t, os.Symlink(realData, dataLink))
	t.Setenv("XDG_DATA_HOME", dataLink)
	root, _, info := prepareInsideTask(t)
	addSecondTask(t, root)
	realWorktree, err := filepath.EvalSymlinks(info.Path)
	require.NoError(t, err)

	out, stderr, err := statusOutput(t, realWorktree, "second")

	require.NoError(t, err, stderr)
	assert.Contains(t, out, "Task: second")
}

func TestPearInsideWorktreeWithLinkedCheckout(t *testing.T) {
	root, _, info := prepareInsideTask(t)
	addSecondTask(t, root)
	checkoutLink := filepath.Join(t.TempDir(), "checkout-link")
	require.NoError(t, os.Symlink(root, checkoutLink))

	// The worktree link points into the checkout path that started it.
	link := filepath.Join(info.Path, ".agents", "work", runTaskID)
	require.NoError(t, os.Remove(link))
	require.NoError(t, os.Symlink(filepath.Join(checkoutLink, ".agents", "work", runTaskID), link))

	out, stderr, err := statusOutput(t, info.Path, "second")

	require.NoError(t, err, stderr)
	assert.Contains(t, out, "Task: second")
}

func TestPearInsideWorktreeWithLostLink(t *testing.T) {
	const message = "This folder is a worktree of pear, but its link to the task files is missing. Start pear in your checkout."
	t.Run("link missing", func(t *testing.T) {
		_, _, info := prepareInsideTask(t)
		require.NoError(t, os.Remove(filepath.Join(info.Path, ".agents", "work", runTaskID)))
		sub := filepath.Join(info.Path, "sub")
		require.NoError(t, os.MkdirAll(sub, 0o755))

		_, stderr, err := statusOutput(t, sub, runTaskID)

		require.Error(t, err)
		assert.Contains(t, stderr, message)
	})
	t.Run("target gone", func(t *testing.T) {
		_, taskDir, info := prepareInsideTask(t)
		require.NoError(t, os.RemoveAll(taskDir))

		_, stderr, err := statusOutput(t, info.Path, runTaskID)

		require.Error(t, err)
		assert.Contains(t, stderr, message)
	})
}
