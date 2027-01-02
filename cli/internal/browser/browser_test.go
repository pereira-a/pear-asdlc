package browser_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/browser"
)

func writeFakeBrowser(t *testing.T, dir, name, logPath string, code int) {
	t.Helper()
	script := "#!/bin/sh\n{\n  printf '%s\\n' \"$0\"\n  for arg in \"$@\"; do printf '%s\\n' \"$arg\"; done\n} > " + logPath + "\nexit " + string(rune('0'+code)) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
}

func fakeBin(t *testing.T, code int) string {
	t.Helper()
	bin := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "browser.log")
	writeFakeBrowser(t, bin, "xdg-open", logPath, code)
	writeFakeBrowser(t, bin, "open", logPath, code)
	t.Setenv("PATH", bin)
	return logPath
}

func TestOpen(t *testing.T) {
	link := "https://example.com/path?x=1"

	t.Run("fake program gets the link", func(t *testing.T) {
		logPath := fakeBin(t, 0)

		err := browser.Open(context.Background(), link)

		require.NoError(t, err)
		data, err := os.ReadFile(logPath)
		require.NoError(t, err)
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		require.Len(t, lines, 2)
		want := "xdg-open"
		if runtime.GOOS == "darwin" {
			want = "open"
		}
		assert.Equal(t, want, filepath.Base(lines[0]))
		assert.Equal(t, link, lines[1])
	})

	t.Run("no program", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())

		err := browser.Open(context.Background(), link)

		require.Error(t, err)
		assert.ErrorIs(t, err, browser.ErrNoProgram)
		assert.Equal(t, "No browser program found. Copy the link.", err.Error())
	})

	t.Run("exit code 3", func(t *testing.T) {
		fakeBin(t, 3)

		err := browser.Open(context.Background(), link)

		require.Error(t, err)
		assert.ErrorIs(t, err, browser.ErrNoProgram)
	})

	t.Run("exit code 4", func(t *testing.T) {
		fakeBin(t, 4)

		err := browser.Open(context.Background(), link)

		require.Error(t, err)
		assert.False(t, errors.Is(err, browser.ErrNoProgram))
		assert.False(t, errors.Is(err, browser.ErrNotWeb))
		assert.Contains(t, err.Error(), "exit status 4")
	})

	badLinks := []struct {
		name string
		link string
	}{
		{name: "file link", link: "file:///x"},
		{name: "option text", link: "--help"},
		{name: "empty text", link: ""},
	}
	for _, tc := range badLinks {
		t.Run(tc.name, func(t *testing.T) {
			logPath := fakeBin(t, 0)

			err := browser.Open(context.Background(), tc.link)

			require.Error(t, err)
			assert.ErrorIs(t, err, browser.ErrNotWeb)
			assert.Equal(t, "The link is not a web address.", err.Error())
			_, statErr := os.Stat(logPath)
			assert.True(t, os.IsNotExist(statErr))
		})
	}
}
