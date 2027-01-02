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
	cases := []struct {
		name       string
		editors    []string
		visual     string
		editor     string
		wantName   string
		wantArgs   []string
		notCreated []string
	}{
		{
			name:       "nvim before VISUAL",
			editors:    []string{"nvim", "visual", "editor"},
			visual:     "visual",
			editor:     "editor",
			wantName:   "nvim",
			notCreated: []string{"visual", "editor"},
		},
		{
			name:       "VISUAL before EDITOR",
			editors:    []string{"visual", "editor"},
			visual:     "visual",
			editor:     "editor",
			wantName:   "visual",
			notCreated: []string{"editor"},
		},
		{
			name:     "only EDITOR",
			editors:  []string{"editor"},
			visual:   "",
			editor:   "editor",
			wantName: "editor",
		},
		{
			name:     "VISUAL with an argument",
			editors:  []string{"visual"},
			visual:   "visual --wait",
			editor:   "",
			wantName: "visual",
			wantArgs: []string{"--wait"},
		},
		{
			name:     "VISUAL with a missing program",
			editors:  []string{"editor"},
			visual:   "missing-editor --wait",
			editor:   "editor",
			wantName: "editor",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			logs := make(map[string]string, len(tc.editors))
			for _, name := range tc.editors {
				logs[name] = writeFakeEditor(t, bin, name, 0)
			}
			t.Setenv("PATH", bin)
			t.Setenv("VISUAL", tc.visual)
			t.Setenv("EDITOR", tc.editor)
			path := artifactPath(t)

			require.NoError(t, editor.Open(context.Background(), path))

			want := append([]string{tc.wantName}, tc.wantArgs...)
			want = append(want, path)
			assert.Equal(t, want, readLog(t, logs[tc.wantName]))
			for _, name := range tc.notCreated {
				assertNotCreated(t, logs[name])
			}
		})
	}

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

func TestCommand(t *testing.T) {
	cases := []struct {
		name     string
		editors  []string
		visual   string
		editor   string
		wantName string
		wantArgs []string
	}{
		{
			name:     "nvim before VISUAL",
			editors:  []string{"nvim", "visual", "editor"},
			visual:   "visual",
			editor:   "editor",
			wantName: "nvim",
		},
		{
			name:     "VISUAL before EDITOR",
			editors:  []string{"visual", "editor"},
			visual:   "visual",
			editor:   "editor",
			wantName: "visual",
		},
		{
			name:     "only EDITOR",
			editors:  []string{"editor"},
			editor:   "editor",
			wantName: "editor",
		},
		{
			name:     "VISUAL with an argument",
			editors:  []string{"visual"},
			visual:   "visual --wait",
			wantName: "visual",
			wantArgs: []string{"--wait"},
		},
		{
			name:     "VISUAL with a missing program",
			editors:  []string{"editor"},
			visual:   "missing-editor --wait",
			editor:   "editor",
			wantName: "editor",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			for _, name := range tc.editors {
				writeFakeEditor(t, bin, name, 0)
			}
			t.Setenv("PATH", bin)
			t.Setenv("VISUAL", tc.visual)
			t.Setenv("EDITOR", tc.editor)
			path := artifactPath(t)

			cmd, err := editor.Command(context.Background(), path)

			require.NoError(t, err)
			assert.Equal(t, tc.wantName, filepath.Base(cmd.Path))
			wantTail := append(append([]string{}, tc.wantArgs...), path)
			assert.Equal(t, wantTail, cmd.Args[1:])
			assert.Nil(t, cmd.Stdin)
			assert.Nil(t, cmd.Stdout)
			assert.Nil(t, cmd.Stderr)
		})
	}

	t.Run("no editor", func(t *testing.T) {
		bin := t.TempDir()
		t.Setenv("PATH", bin)
		t.Setenv("VISUAL", "missing-visual-secret --flag")
		t.Setenv("EDITOR", "missing-editor-secret")
		path := artifactPath(t)

		cmd, err := editor.Command(context.Background(), path)

		require.Error(t, err)
		assert.Nil(t, cmd)
		assert.Contains(t, err.Error(), "no editor is available")
		assert.NotContains(t, err.Error(), "missing-visual-secret")
		assert.NotContains(t, err.Error(), "missing-editor-secret")
	})
}
