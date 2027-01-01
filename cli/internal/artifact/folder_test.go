package artifact_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestFindRoot(t *testing.T) {
	t.Run("subfolder of a folder with .git directory", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, ".git"), 0o755))
		start := filepath.Join(root, "a", "b")
		require.NoError(t, os.MkdirAll(start, 0o755))

		got, err := artifact.FindRoot(start)

		require.NoError(t, err)
		assert.Equal(t, root, got)
	})

	t.Run(".git as a file", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: elsewhere\n"), 0o644))

		got, err := artifact.FindRoot(root)

		require.NoError(t, err)
		assert.Equal(t, root, got)
	})

	t.Run("no .git", func(t *testing.T) {
		start := t.TempDir()

		_, err := artifact.FindRoot(start)

		require.Error(t, err)
		assert.Contains(t, err.Error(), ".git")
	})
}

func TestTaskDir(t *testing.T) {
	t.Run("valid task ID", func(t *testing.T) {
		root := t.TempDir()
		want := filepath.Join(root, ".agents", "work", "my-task")
		require.NoError(t, os.MkdirAll(want, 0o755))

		got, err := artifact.TaskDir(root, "my-task")

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	cases := []struct {
		name   string
		taskID string
	}{
		{name: "empty ID", taskID: ""},
		{name: "dot", taskID: "."},
		{name: "double dot", taskID: ".."},
		{name: "escapes work folder", taskID: "../other"},
		{name: "two segments", taskID: "a/b"},
		{name: "absolute path", taskID: "/tmp/other"},
		{name: "unknown task", taskID: "unknown-task"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()

			_, err := artifact.TaskDir(root, tc.taskID)

			require.Error(t, err)
			if tc.taskID != "" {
				assert.Contains(t, err.Error(), tc.taskID)
			}
		})
	}
}

func TestCreateTaskDir(t *testing.T) {
	t.Run("new folder", func(t *testing.T) {
		root := t.TempDir()
		want := filepath.Join(root, ".agents", "work", "my-task")

		got, err := artifact.CreateTaskDir(root, "my-task")

		require.NoError(t, err)
		assert.Equal(t, want, got)
		info, err := os.Stat(want)
		require.NoError(t, err)
		assert.True(t, info.IsDir())
	})

	t.Run("existing folder", func(t *testing.T) {
		root := t.TempDir()
		want := filepath.Join(root, ".agents", "work", "my-task")
		require.NoError(t, os.MkdirAll(want, 0o755))

		got, err := artifact.CreateTaskDir(root, "my-task")

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	cases := []struct {
		name   string
		taskID string
	}{
		{name: "escapes work folder", taskID: "../other"},
		{name: "two segments", taskID: "a/b"},
		{name: "leading hyphen", taskID: "-x"},
		{name: "space", taskID: "a b"},
		{name: "empty ID", taskID: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()

			_, err := artifact.CreateTaskDir(root, tc.taskID)

			require.Error(t, err)
		})
	}
}

func TestTaskDirs(t *testing.T) {
	t.Run("valid folders", func(t *testing.T) {
		root := t.TempDir()
		work := filepath.Join(root, ".agents", "work")
		require.NoError(t, os.MkdirAll(filepath.Join(work, "task-b"), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(work, "task-a"), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(work, "bad name"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(work, "a-file"), []byte("x"), 0o644))

		got, err := artifact.TaskDirs(root)

		require.NoError(t, err)
		assert.Equal(t, []string{
			filepath.Join(work, "task-a"),
			filepath.Join(work, "task-b"),
		}, got)
	})

	t.Run("no .agents/work", func(t *testing.T) {
		got, err := artifact.TaskDirs(t.TempDir())

		require.NoError(t, err)
		assert.Nil(t, got)
	})
}
