package editor_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/editor"
)

func TestOpen(t *testing.T) {
	t.Run("nvim before VISUAL", func(t *testing.T) {
		bin := t.TempDir()
		nvimLog := writeFakeEditor(t, bin, "nvim", 0)
		visualLog := writeFakeEditor(t, bin, "visual", 0)
		editorLog := writeFakeEditor(t, bin, "editor", 0)
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "visual")
		t.Setenv("EDITOR", "editor")
		path := artifactPath(t)

		require.NoError(t, editor.Open(context.Background(), path))

		assert.Equal(t, []string{"nvim", path}, readLog(t, nvimLog))
		assertNotCreated(t, visualLog)
		assertNotCreated(t, editorLog)
	})

	t.Run("VISUAL before EDITOR", func(t *testing.T) {
		bin := t.TempDir()
		visualLog := writeFakeEditor(t, bin, "visual", 0)
		editorLog := writeFakeEditor(t, bin, "editor", 0)
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "visual")
		t.Setenv("EDITOR", "editor")
		path := artifactPath(t)

		require.NoError(t, editor.Open(context.Background(), path))

		assert.Equal(t, []string{"visual", path}, readLog(t, visualLog))
		assertNotCreated(t, editorLog)
	})

	t.Run("only EDITOR", func(t *testing.T) {
		bin := t.TempDir()
		editorLog := writeFakeEditor(t, bin, "editor", 0)
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "editor")
		path := artifactPath(t)

		require.NoError(t, editor.Open(context.Background(), path))

		assert.Equal(t, []string{"editor", path}, readLog(t, editorLog))
	})

	t.Run("VISUAL with an argument", func(t *testing.T) {
		bin := t.TempDir()
		visualLog := writeFakeEditor(t, bin, "visual", 0)
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "visual --wait")
		t.Setenv("EDITOR", "")
		path := artifactPath(t)

		require.NoError(t, editor.Open(context.Background(), path))

		assert.Equal(t, []string{"visual", "--wait", path}, readLog(t, visualLog))
	})

	t.Run("VISUAL with a missing program", func(t *testing.T) {
		bin := t.TempDir()
		editorLog := writeFakeEditor(t, bin, "editor", 0)
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "missing-editor --wait")
		t.Setenv("EDITOR", "editor")
		path := artifactPath(t)

		require.NoError(t, editor.Open(context.Background(), path))

		assert.Equal(t, []string{"editor", path}, readLog(t, editorLog))
	})

	t.Run("no editor", func(t *testing.T) {
		bin := t.TempDir()
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "missing-visual-secret --flag")
		t.Setenv("EDITOR", "missing-editor-secret")
		path := artifactPath(t)

		err := editor.Open(context.Background(), path)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "no editor is available")
		assert.Contains(t, err.Error(), "$VISUAL")
		assert.Contains(t, err.Error(), "$EDITOR")
		assert.NotContains(t, err.Error(), "missing-visual-secret")
		assert.NotContains(t, err.Error(), "missing-editor-secret")
	})

	t.Run("editor fails", func(t *testing.T) {
		bin := t.TempDir()
		writeFakeEditor(t, bin, "failing-editor", 1)
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "failing-editor")
		path := artifactPath(t)

		err := editor.Open(context.Background(), path)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "editor: exit status 1")
		assert.NotContains(t, err.Error(), "failing-editor")
	})
}

// writeFakeEditor writes a script that logs its name and arguments, then exits with code.
func writeFakeEditor(t *testing.T, dir, name string, code int) string {
	t.Helper()

	logPath := filepath.Join(t.TempDir(), name+".log")
	script := fmt.Sprintf("#!/bin/sh\n{\n  printf '%%s\\n' %q\n  for arg in \"$@\"; do printf '%%s\\n' \"$arg\"; done\n} > %q\nexit %d\n",
		name, logPath, code)
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
	return logPath
}

func artifactPath(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "artifact.md")
	require.NoError(t, os.WriteFile(path, []byte("text\n"), 0o644))
	return path
}

func readLog(t *testing.T, path string) []string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func assertNotCreated(t *testing.T, path string) {
	t.Helper()

	_, err := os.Stat(path)
	require.Error(t, err)
	assert.True(t, os.IsNotExist(err))
}
