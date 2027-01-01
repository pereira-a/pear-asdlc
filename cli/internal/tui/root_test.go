package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

type stubScreen struct {
	updates int
}

func (s *stubScreen) update(tea.Msg) tea.Cmd {
	s.updates++
	return nil
}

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
