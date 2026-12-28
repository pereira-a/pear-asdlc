package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrinterMarksEachStyle(t *testing.T) {
	size := func() (int, int, error) { return 100, 24, nil }
	var plainOut, plainErr bytes.Buffer
	plain := New(&plainOut, &plainErr)
	var termOut, termErr bytes.Buffer
	terminal := NewTerminal(&termOut, &termErr, size)

	for _, p := range []*Printer{plain, terminal} {
		require.NoError(t, p.Info("info line"))
		require.NoError(t, p.Agent("agent line"))
		require.NoError(t, p.NeedsUser("need line"))
		require.NoError(t, p.Stopped("stopped: the task waits for you"))
		require.NoError(t, p.Failure("pi failed"))
	}

	assert.Contains(t, plainOut.String(), "  info line")
	assert.Contains(t, plainOut.String(), "  ┃ agent line")
	assert.Contains(t, plainOut.String(), "▶ need line")
	assert.Contains(t, plainErr.String(), "▶ stopped: the task waits for you")
	assert.Contains(t, plainErr.String(), "✗ pi failed")

	assert.NotContains(t, plainOut.String(), "\x1b")
	assert.NotContains(t, plainErr.String(), "\x1b")
	assert.Contains(t, termOut.String(), "\x1b[")
	assert.Contains(t, termErr.String(), "\x1b[")

	assert.Equal(t, plainOut.String(), ansi.Strip(termOut.String()))
	assert.Equal(t, plainErr.String(), ansi.Strip(termErr.String()))
}

func TestNewUsesPlainOutputWithoutTerminal(t *testing.T) {
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "first"))
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	other, err := os.Create(filepath.Join(dir, "second"))
	require.NoError(t, err)
	defer func() { _ = other.Close() }()

	cases := []struct {
		name   string
		out    io.Writer
		errOut io.Writer
	}{
		{name: "both buffers", out: &bytes.Buffer{}, errOut: &bytes.Buffer{}},
		{name: "regular file and buffer", out: file, errOut: &bytes.Buffer{}},
		{name: "buffer and regular file", out: &bytes.Buffer{}, errOut: other},
		{name: "both regular files", out: file, errOut: other},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.False(t, New(tc.out, tc.errOut).terminal)
		})
	}
}
