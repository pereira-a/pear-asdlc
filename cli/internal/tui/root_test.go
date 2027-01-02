package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

type stubScreen struct {
	updates int
	last    tea.Msg
	cmd     tea.Cmd
	h       header
	ran     bool
}

func (s *stubScreen) update(msg tea.Msg) tea.Cmd {
	s.updates++
	s.last = msg
	return s.cmd
}

func (s *stubScreen) header(int) header    { return s.h }
func (s *stubScreen) view(int, int) string { return "stub screen" }
func (s *stubScreen) keys() []key.Binding  { return nil }
func (s *stubScreen) prompt() string       { return "" }
func (s *stubScreen) typing() bool         { return false }

func newRootTest(t *testing.T, width, height int) *rootModel {
	t.Helper()
	m := newRoot(context.Background(), "/project/pear-asdlc", app.NewTaskList("/project/pear-asdlc"), newStyles(false))
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func TestRoot(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("window below 60 by 16", func(t *testing.T) {
		m := newRootTest(t, 59, 24)
		assert.Equal(t, "Make the window larger. pear needs 60 by 16.", m.View().Content)

		m = newRootTest(t, 60, 15)
		assert.Equal(t, "Make the window larger. pear needs 60 by 16.", m.View().Content)
	})

	t.Run("no tasks", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		assert.NotContains(t, m.View().Content, "No tasks yet")
		m.Update(readMsg{tasks: nil, at: now})
		assert.Contains(t, m.View().Content, "No tasks yet. Run pear run <task-id> <spec> to start one.")
	})

	t.Run("read error keeps the tasks", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.Update(readMsg{tasks: []app.TaskSummary{simpleTask("task-a", "Task A", app.GroupReady)}, at: now})
		m.Update(readMsg{err: errors.New("read failed"), at: now.Add(time.Second)})

		content := m.View().Content
		assert.Contains(t, content, "task-a")
		assert.Contains(t, content, "Task A")
		assert.Contains(t, content, "read failed")
		assert.Contains(t, content, "✗")
		require.Len(t, m.tasks, 1)
	})

	t.Run("question mark and esc", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.Update(readMsg{tasks: []app.TaskSummary{simpleTask("task-a", "Task A", app.GroupReady)}, at: now})
		m.Update(keyText('?'))
		require.NotNil(t, m.dlg)
		content := m.View().Content
		assert.Contains(t, content, "Keys")
		assert.Contains(t, content, "quit from everywhere")
		m.Update(keyCode(tea.KeyEsc))
		assert.Nil(t, m.dlg)
		assert.NotContains(t, m.View().Content, "quit from everywhere")
	})

	t.Run("ctrl+c in a dialog", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.Update(keyText('?'))
		require.NotNil(t, m.dlg)
		_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		require.NotNil(t, cmd)
		assert.Equal(t, tea.QuitMsg{}, cmd())
	})

	t.Run("back to the screen below", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		second := &stubScreen{}
		m.screens = append(m.screens, second)
		m.Update(keyCode(tea.KeyEsc))
		assert.Len(t, m.screens, 1)
	})
}

func TestKeysWorkDuringSlowRead(t *testing.T) {
	m := newRootTest(t, 80, 24)
	m.Update(readMsg{tasks: []app.TaskSummary{
		simpleTask("A", "First", app.GroupReady),
		simpleTask("B", "Second", app.GroupReady),
	}, at: time.Now()})
	l := m.topScreen().(*listScreen)
	require.Equal(t, "A", l.cursorID)

	started := make(chan struct{})
	block := make(chan struct{})
	done := make(chan tea.Msg, 1)
	m.readCmd = func() tea.Msg {
		close(started)
		<-block
		return readMsg{at: time.Now()}
	}
	cmd := m.Init()
	go func() { done <- cmd() }()
	<-started

	m.Update(keyCode(tea.KeyDown))
	assert.Equal(t, "B", l.cursorID)

	close(block)
	<-done
}

func TestRootHeader(t *testing.T) {
	t.Run("task and title", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.screens = []screen{&stubScreen{h: header{task: "M9", title: "Headless PR phase"}}}

		lines := trimmedLines(ansi.Strip(m.View().Content))

		assert.Equal(t, " pear   pear-asdlc › M9  Headless PR phase", lines[0])
	})

	t.Run("file keeps path and count", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.screens = []screen{&stubScreen{h: header{task: "M9", file: "specs/M9.md"}}}
		m.Update(readMsg{tasks: []app.TaskSummary{simpleTask("A", "Task A", app.GroupNeedsYou)}, at: time.Now()})

		lines := trimmedLines(ansi.Strip(m.View().Content))

		assert.Equal(t, " pear   M9 › specs/M9.md                                          ◆ 1 needs you", lines[0])
	})

	t.Run("phases and gap change the body height", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.screens = []screen{&stubScreen{h: header{task: "M9", phases: " 0 task  1✓ingest", gap: " gap row"}}}

		lines := trimmedLines(ansi.Strip(m.View().Content))
		require.Len(t, lines, 24)
		assert.Equal(t, " 0 task  1✓ingest", lines[1])
		assert.Equal(t, strings.Repeat("─", 80), lines[2])
		assert.Equal(t, " gap row", lines[3])
		assert.Equal(t, "stub screen", lines[4])

		m.screens = []screen{&stubScreen{h: header{task: "M9"}}}
		lines = trimmedLines(ansi.Strip(m.View().Content))
		assert.Equal(t, "stub screen", lines[3])
	})

	t.Run("long title is cut before the project", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.screens = []screen{&stubScreen{h: header{task: "M9", title: strings.Repeat("long title ", 12)}}}

		line := trimmedLines(ansi.Strip(m.View().Content))[0]

		assert.LessOrEqual(t, ansi.StringWidth(line), 79)
		assert.Contains(t, line, "pear-asdlc")
		assert.Contains(t, line, "M9")
		assert.Contains(t, line, "…")
	})

	t.Run("long project is cut", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.project = strings.Repeat("project", 20)
		m.screens = []screen{&stubScreen{h: header{task: "M9", title: "ok"}}}

		line := trimmedLines(ansi.Strip(m.View().Content))[0]

		assert.LessOrEqual(t, ansi.StringWidth(line), 79)
		assert.Contains(t, line, "M9")
		assert.NotContains(t, line, "ok")
		assert.Contains(t, line, "…")
	})

	t.Run("error replaces gap", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.screens = []screen{&stubScreen{h: header{gap: " gap row"}}}
		now := time.Now()
		m.Update(readMsg{tasks: []app.TaskSummary{simpleTask("A", "Task A", app.GroupReady)}, at: now})
		m.Update(readMsg{err: errors.New("read failed"), at: now})

		lines := trimmedLines(ansi.Strip(m.View().Content))

		assert.Contains(t, lines[2], "✗ read failed")
		assert.NotContains(t, m.View().Content, "gap row")
	})
}

func executeCmd(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			executeCmd(c)
		}
	}
}

func TestRootMessages(t *testing.T) {
	t.Run("new size goes to all screens", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		one, two := &stubScreen{}, &stubScreen{}
		one.cmd = func() tea.Msg { one.ran = true; return nil }
		two.cmd = func() tea.Msg { two.ran = true; return nil }
		m.screens = append(m.screens, one, two)

		_, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		executeCmd(cmd)

		assert.Equal(t, 1, one.updates)
		assert.Equal(t, 1, two.updates)
		size, ok := one.last.(tea.WindowSizeMsg)
		require.True(t, ok)
		assert.Equal(t, 100, size.Width)
		assert.True(t, one.ran)
		assert.True(t, two.ran)
	})

	t.Run("new tasks go to all screens", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		one, two := &stubScreen{}, &stubScreen{}
		one.cmd = func() tea.Msg { one.ran = true; return nil }
		two.cmd = func() tea.Msg { two.ran = true; return nil }
		m.screens = append(m.screens, one, two)
		now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

		_, cmd := m.Update(tasksMsg{tasks: []app.TaskSummary{simpleTask("A", "Task A", app.GroupReady)}, now: now})
		executeCmd(cmd)

		assert.Equal(t, 1, one.updates)
		assert.Equal(t, 1, two.updates)
		_, ok := one.last.(tasksMsg)
		assert.True(t, ok)
		assert.True(t, one.ran)
		assert.True(t, two.ran)
	})

	t.Run("notice goes away with the next key", func(t *testing.T) {
		m := newRootTest(t, 80, 24)
		m.Update(readMsg{tasks: []app.TaskSummary{simpleTask("A", "Task A", app.GroupReady)}, at: time.Now()})
		m.Update(noticeMsg{text: "Saved the file."})

		content := ansi.Strip(m.View().Content)
		assert.Contains(t, lastLineOf(content), "Saved the file.")
		assert.NotContains(t, lastLineOf(content), "move")

		m.Update(keyText('j'))
		last := lastLineOf(ansi.Strip(m.View().Content))
		assert.NotContains(t, last, "Saved the file.")
		assert.Contains(t, last, "move")
	})
}

func lastLineOf(content string) string {
	lines := strings.Split(content, "\n")
	return lines[len(lines)-1]
}
