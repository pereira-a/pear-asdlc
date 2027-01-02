package tui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

const (
	enterAltScreen = "\x1b[?1049h"
	exitAltScreen  = "\x1b[?1049l"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func TestProgramFollowsDisk(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".agents", "work", "task-a")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	ingest := func(title string) string {
		return "---\ntask_id: task-a\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ntask_title: \"" + title + "\"\n---\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(ingest("Initial title")), 0o644))

	inReader, inWriter := io.Pipe()
	defer func() { _ = inReader.Close() }()
	defer func() { _ = inWriter.Close() }()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- Run(context.Background(), root, inReader, &out, tea.WithWindowSize(80, 24))
	}()
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "Initial title")
	}, 2*time.Second, 10*time.Millisecond)

	start := time.Now()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(ingest("Updated title")), 0o644))
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "Updated")
	}, 2*time.Second, 10*time.Millisecond)
	assert.Less(t, time.Since(start), 2*time.Second)

	_, err := io.WriteString(inWriter, "q")
	require.NoError(t, err)
	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit")
	}
}

func TestProgramRestoresTerminal(t *testing.T) {
	t.Run("after q", func(t *testing.T) {
		var out lockedBuffer
		err := Run(context.Background(), t.TempDir(), strings.NewReader("q"), &out, tea.WithWindowSize(80, 24))
		require.NoError(t, err)
		assertClosedFullScreen(t, out.String())
	})

	t.Run("after ctrl+c", func(t *testing.T) {
		var out lockedBuffer
		err := Run(context.Background(), t.TempDir(), strings.NewReader("\x03"), &out, tea.WithWindowSize(80, 24))
		require.NoError(t, err)
		assertClosedFullScreen(t, out.String())
	})

	t.Run("after a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		inReader, inWriter := io.Pipe()
		defer func() { _ = inReader.Close() }()
		defer func() { _ = inWriter.Close() }()
		var out lockedBuffer
		done := make(chan error, 1)
		go func() {
			done <- Run(ctx, t.TempDir(), inReader, &out, tea.WithWindowSize(80, 24))
		}()
		require.Eventually(t, func() bool {
			return strings.Contains(out.String(), enterAltScreen)
		}, 2*time.Second, 10*time.Millisecond)
		cancel()
		select {
		case err := <-done:
			require.Error(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("program did not stop after cancel")
		}
		assertClosedFullScreen(t, out.String())
	})

	t.Run("after a panic", func(t *testing.T) {
		root := t.TempDir()
		m := newRoot(context.Background(), root, app.NewTaskList(root), newStyles(false))
		screen := &panicScreen{}
		m.screens = append(m.screens, screen)
		var out lockedBuffer
		p := newProgram(m, nil, &out, tea.WithWindowSize(80, 24))
		done := make(chan error, 1)
		go func() {
			_, err := p.Run()
			done <- err
		}()
		require.Eventually(t, func() bool {
			return strings.Contains(out.String(), enterAltScreen)
		}, 2*time.Second, 10*time.Millisecond)
		p.Send(panicTrigger{})
		select {
		case err := <-done:
			require.Error(t, err)
			assert.True(t, errors.Is(err, tea.ErrProgramPanic), err)
		case <-time.After(5 * time.Second):
			t.Fatal("program did not stop after panic")
		}
		assertClosedFullScreen(t, out.String())
	})
}

func assertClosedFullScreen(t *testing.T, out string) {
	t.Helper()
	enter := strings.Index(out, enterAltScreen)
	exit := strings.LastIndex(out, exitAltScreen)
	require.GreaterOrEqual(t, enter, 0, "no alt screen enter in %q", out)
	require.GreaterOrEqual(t, exit, 0, "no alt screen exit in %q", out)
	assert.Greater(t, exit, enter)
}

type panicTrigger struct{}

type panicScreen struct {
	panicNow bool
}

func (p *panicScreen) update(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(panicTrigger); ok {
		p.panicNow = true
	}
	return nil
}
func (p *panicScreen) view(int, int) string {
	if p.panicNow {
		panic("boom")
	}
	return "stub"
}
func (*panicScreen) header(int) header   { return header{} }
func (*panicScreen) keys() []key.Binding { return nil }
func (*panicScreen) prompt() string      { return "" }
func (*panicScreen) typing() bool        { return false }
