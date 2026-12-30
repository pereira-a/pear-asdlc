package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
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
		p.Info("info line")
		p.Agent("agent line")
		p.Stopped("stopped: the task waits for you")
		p.Failure("pi failed")
		require.NoError(t, p.Err())
	}

	assert.Contains(t, plainOut.String(), "  info line")
	assert.Contains(t, plainOut.String(), "  ┃ agent line")
	assert.Contains(t, plainErr.String(), "▶ stopped: the task waits for you")
	assert.Contains(t, plainErr.String(), "✗ pi failed")

	assert.NotContains(t, plainOut.String(), "\x1b")
	assert.NotContains(t, plainErr.String(), "\x1b")
	assert.Contains(t, termOut.String(), "\x1b[")
	assert.Contains(t, termErr.String(), "\x1b[")

	assert.Equal(t, plainOut.String(), ansi.Strip(termOut.String()))
	assert.Equal(t, plainErr.String(), ansi.Strip(termErr.String()))
}

type failingWriter struct {
	err   error
	calls int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls > 1 {
		return 0, w.err
	}
	return len(p), nil
}

func TestPrinterKeepsFirstWriteError(t *testing.T) {
	first := errors.New("first write failed")
	writer := &failingWriter{err: first}
	p := New(writer, writer)

	p.Info("first line")
	require.NoError(t, p.Err())

	p.Info("second line")
	p.Agent("agent line")
	p.Stopped("stopped")
	p.Failure("failed")
	require.ErrorIs(t, p.Err(), first)
}

func TestPrinterRespectsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var out, errOut bytes.Buffer
	p := NewTerminal(&out, &errOut, func() (int, int, error) { return 100, 24, nil })
	p.Info("info line")
	p.Agent("agent line")
	p.Stopped("stopped: the task waits for you")
	p.Failure("pi failed")
	require.NoError(t, p.Err())

	var plainOut, plainErr bytes.Buffer
	plain := New(&plainOut, &plainErr)
	plain.Info("info line")
	plain.Agent("agent line")
	plain.Stopped("stopped: the task waits for you")
	plain.Failure("pi failed")
	assert.Equal(t, plainOut.String(), ansi.Strip(out.String()))
	assert.Equal(t, plainErr.String(), ansi.Strip(errOut.String()))

	ph := p.StartPhase("implement", "model", "")
	ph.Fail("provider failed", "", "All the final message.")
	require.NoError(t, p.Err())
	colorCode := regexp.MustCompile(`\x1b\[[0-9;]*(3[0-7]|9[0-7]|38|48)[;0-9]*m`)
	assert.NotRegexp(t, colorCode, out.String()+errOut.String())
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
