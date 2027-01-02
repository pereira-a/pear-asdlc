package tui

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

var testNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func simpleTask(id, title string, group app.TaskGroup) app.TaskSummary {
	return app.TaskSummary{
		ID: id, Title: title, Group: group, Phase: artifact.PhasePlan,
		Phases:  phaseStatuses(pipeline.StateDone, pipeline.StateDone, pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted),
		Need:    "plan is next",
		Changed: testNow,
	}
}

func newTestList(t *testing.T, width int, tasks []app.TaskSummary) *listScreen {
	t.Helper()
	l := newListScreen(newStyles(false))
	l.update(tea.WindowSizeMsg{Width: width, Height: 24})
	l.update(tasksMsg{tasks: tasks, now: testNow})
	return l
}

func cursorLine(lines []string) int {
	for i, line := range lines {
		if strings.HasPrefix(ansi.Strip(line), "›") {
			return i
		}
	}
	return -1
}

func TestListKeepsCursorOnTask(t *testing.T) {
	t.Run("new order", func(t *testing.T) {
		l := newTestList(t, 80, []app.TaskSummary{
			simpleTask("A", "First", app.GroupReady),
			simpleTask("B", "Second", app.GroupReady),
			simpleTask("C", "Third", app.GroupReady),
		})
		l.update(keyCode(tea.KeyDown))
		require.Equal(t, "B", l.cursorID)

		l.update(tasksMsg{tasks: []app.TaskSummary{
			simpleTask("C", "Third", app.GroupReady),
			simpleTask("B", "Second", app.GroupReady),
			simpleTask("A", "First", app.GroupReady),
		}, now: testNow})

		assert.Equal(t, "B", l.cursorID)
		assert.Equal(t, 1, l.cursorPos)
		lines := strings.Split(l.view(80, 19), "\n")
		assert.Contains(t, strings.Split(ansi.Strip(lines[cursorLine(lines)]), " ")[0], "›")
	})

	t.Run("task that goes away", func(t *testing.T) {
		l := newTestList(t, 80, []app.TaskSummary{
			simpleTask("A", "First", app.GroupReady),
			simpleTask("B", "Second", app.GroupReady),
			simpleTask("C", "Third", app.GroupReady),
		})
		l.update(keyCode(tea.KeyDown))
		require.Equal(t, "B", l.cursorID)

		l.update(tasksMsg{tasks: []app.TaskSummary{
			simpleTask("A", "First", app.GroupReady),
			simpleTask("C", "Third", app.GroupReady),
		}, now: testNow})

		assert.Equal(t, "C", l.cursorID)
		assert.Equal(t, 1, l.cursorPos)
	})

	t.Run("task that goes to the closed group", func(t *testing.T) {
		l := newTestList(t, 80, []app.TaskSummary{
			simpleTask("A", "First", app.GroupReady),
			simpleTask("B", "Second", app.GroupReady),
			simpleTask("D", "Done one", app.GroupDone),
		})
		l.update(keyCode(tea.KeyDown))
		require.Equal(t, "B", l.cursorID)

		l.update(tasksMsg{tasks: []app.TaskSummary{
			simpleTask("A", "First", app.GroupReady),
			simpleTask("B", "Second", app.GroupDone),
			simpleTask("D", "Done one", app.GroupDone),
		}, now: testNow})

		assert.Equal(t, doneCursorID, l.cursorID)
		lines := strings.Split(l.view(80, 19), "\n")
		assert.Contains(t, ansi.Strip(lines[cursorLine(lines)]), "Done")
	})
}

func TestListKeys(t *testing.T) {
	var tasks []app.TaskSummary
	for i := range 30 {
		tasks = append(tasks, simpleTask(fmt.Sprintf("A%02d", i), fmt.Sprintf("Task %02d", i), app.GroupReady))
	}
	tasks = append(tasks,
		simpleTask("D1", "Done one", app.GroupDone),
		simpleTask("D2", "Done two", app.GroupDone),
	)
	l := newTestList(t, 80, tasks)
	require.Equal(t, "A00", l.cursorID)

	l.update(keyCode(tea.KeyDown))
	assert.Equal(t, "A01", l.cursorID)
	l.update(keyCode(tea.KeyUp))
	assert.Equal(t, "A00", l.cursorID)
	l.update(keyText('j'))
	assert.Equal(t, "A01", l.cursorID)
	l.update(keyText('k'))
	assert.Equal(t, "A00", l.cursorID)

	l.update(keyCode(tea.KeyPgDown))
	assert.Equal(t, "A19", l.cursorID)
	l.update(keyCode(tea.KeyPgUp))
	assert.Equal(t, "A00", l.cursorID)

	l.update(keyCode(tea.KeyPgDown))
	l.update(keyCode(tea.KeyPgDown))
	require.Equal(t, doneCursorID, l.cursorID)

	l.update(keyCode(tea.KeyEnter))
	assert.True(t, l.doneOpen)
	l.update(keyCode(tea.KeyDown))
	assert.Equal(t, "D1", l.cursorID)
	l.update(keyCode(tea.KeyLeft))
	assert.False(t, l.doneOpen)
	assert.Equal(t, doneCursorID, l.cursorID)

	l.update(keyCode(tea.KeyRight))
	assert.True(t, l.doneOpen)
	l.update(keyCode(tea.KeyEnter))
	assert.False(t, l.doneOpen)
	l.update(keyText('l'))
	assert.True(t, l.doneOpen)
	l.update(keyText('h'))
	assert.False(t, l.doneOpen)
	assert.Equal(t, doneCursorID, l.cursorID)

	cmd := l.update(keyText('q'))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
}

func TestListFilter(t *testing.T) {
	tasks := []app.TaskSummary{
		simpleTask("alpha", "First task", app.GroupReady),
		simpleTask("beta", "Second task", app.GroupReady),
		simpleTask("done-one", "Finished thing", app.GroupDone),
	}
	l := newTestList(t, 80, tasks)

	l.update(keyText('/'))
	require.True(t, l.filtering)
	cmd := l.update(keyText('q'))
	assert.Nil(t, cmd)
	assert.True(t, l.filtering)
	assert.Equal(t, "q", l.filterText)
	assert.Contains(t, ansi.Strip(l.view(80, 19)), `No task matches "q". esc clears the filter.`)

	l.update(keyCode(tea.KeyEsc))
	assert.False(t, l.filtering)
	assert.Equal(t, "", l.filterText)

	l.update(keyText('/'))
	for _, r := range "ALPH" {
		l.update(keyText(r))
	}
	body := ansi.Strip(l.view(80, 19))
	assert.Contains(t, body, "alpha")
	assert.NotContains(t, body, "beta")
	l.update(keyCode(tea.KeyEnter))
	assert.False(t, l.filtering)
	assert.Equal(t, "ALPH", l.filterText)
	body = ansi.Strip(l.view(80, 19))
	assert.Contains(t, body, "alpha")
	assert.NotContains(t, body, "beta")

	l.update(keyCode(tea.KeyEsc))
	assert.Equal(t, "", l.filterText)
	body = ansi.Strip(l.view(80, 19))
	assert.Contains(t, body, "alpha")
	assert.Contains(t, body, "beta")

	l.update(keyText('/'))
	for _, r := range "second" {
		l.update(keyText(r))
	}
	body = ansi.Strip(l.view(80, 19))
	assert.Contains(t, body, "beta")
	assert.NotContains(t, body, "alpha")
	l.update(keyCode(tea.KeyEsc))

	l.update(keyText('/'))
	for _, r := range "finished" {
		l.update(keyText(r))
	}
	body = ansi.Strip(l.view(80, 19))
	assert.Contains(t, body, "done-one")
	l.update(keyCode(tea.KeyEsc))

	l.update(keyText('/'))
	for _, r := range "xyz" {
		l.update(keyText(r))
	}
	assert.Contains(t, ansi.Strip(l.view(80, 19)), `No task matches "xyz". esc clears the filter.`)
}

func TestListFilterIgnoresDoneKeys(t *testing.T) {
	tasks := []app.TaskSummary{
		simpleTask("alpha", "Ready task", app.GroupReady),
		simpleTask("done-one", "Finished thing", app.GroupDone),
	}
	keyCases := []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{"enter", keyCode(tea.KeyEnter)},
		{"right", keyCode(tea.KeyRight)},
		{"l", keyText('l')},
		{"left", keyCode(tea.KeyLeft)},
		{"h", keyText('h')},
	}
	for _, initialOpen := range []bool{false, true} {
		for _, tc := range keyCases {
			t.Run(fmt.Sprintf("%s open=%v", tc.name, initialOpen), func(t *testing.T) {
				l := newTestList(t, 80, tasks)
				l.doneOpen = initialOpen
				l.update(keyText('/'))
				for _, r := range "finished" {
					l.update(keyText(r))
				}
				l.update(keyCode(tea.KeyEnter))
				require.Equal(t, "finished", l.filterText)
				require.Equal(t, doneCursorID, l.cursorID)
				for _, b := range l.keys() {
					assert.NotEqual(t, "enter", b.Help().Key)
				}

				l.update(tc.msg)
				assert.Equal(t, initialOpen, l.doneOpen)
				assert.Equal(t, doneCursorID, l.cursorID)

				l.update(keyCode(tea.KeyEsc))
				assert.Equal(t, "", l.filterText)
				assert.Equal(t, initialOpen, l.doneOpen)
				body := ansi.Strip(l.view(80, 19))
				assert.Contains(t, body, "Done")
				if initialOpen {
					assert.Contains(t, body, "done-one")
				} else {
					assert.NotContains(t, body, "done-one")
				}
			})
		}
	}
}

var colorCode = regexp.MustCompile(`\x1b\[[0-9;]*(3[0-8]|4[0-8]|9[0-7]|10[0-7])`)

func TestListWithoutColor(t *testing.T) {
	tasks := sampleTasks(testNow)
	tasks = append(tasks, app.TaskSummary{
		ID: "states", Title: "States", Group: app.GroupReady, Phase: artifact.PhaseVerify,
		Phases: phaseStatuses(
			pipeline.StateOutOfDate, pipeline.StateInProgress, pipeline.StateSkipped,
			pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
		),
		Need: "verify is next", Changed: testNow,
	})
	l := newTestList(t, 120, tasks)

	out := l.view(120, 19)
	plain := ansi.Strip(out)

	assert.NotRegexp(t, colorCode, out)
	assert.Contains(t, out, "\x1b[7m")
	assert.Contains(t, plain, "Needs you")
	assert.Contains(t, plain, "Failed")
	assert.Contains(t, plain, "Ready")
	assert.Contains(t, plain, "Done")
	assert.Contains(t, plain, "Markdown with goldmark")
	assert.Contains(t, plain, "plan review, 7 decisions")
	for _, symbol := range []string{"✓", "◆", "✗", "↻", "○", "–"} {
		assert.Contains(t, plain, symbol)
	}
}

func TestListScrolls(t *testing.T) {
	var tasks []app.TaskSummary
	for i := range 50 {
		tasks = append(tasks, simpleTask(fmt.Sprintf("task-%02d", i), fmt.Sprintf("Task %02d", i), app.GroupReady))
	}
	l := newTestList(t, 80, tasks)

	first := strings.Split(l.view(80, 19), "\n")
	require.Len(t, first, 19)
	cursor := cursorLine(first)
	require.GreaterOrEqual(t, cursor, 0)
	assert.Contains(t, ansi.Strip(first[cursor]), "task-00")

	for range 25 {
		l.update(keyCode(tea.KeyDown))
	}
	middle := strings.Split(l.view(80, 19), "\n")
	cursor = cursorLine(middle)
	require.GreaterOrEqual(t, cursor, 0)
	assert.Contains(t, ansi.Strip(middle[cursor]), "task-25")

	for range 24 {
		l.update(keyCode(tea.KeyDown))
	}
	last := strings.Split(l.view(80, 19), "\n")
	cursor = cursorLine(last)
	require.GreaterOrEqual(t, cursor, 0)
	assert.Contains(t, ansi.Strip(last[cursor]), "task-49")
}

func TestListOpensTask(t *testing.T) {
	tasks := []app.TaskSummary{
		simpleTask("A", "Alpha task", app.GroupNeedsYou),
		simpleTask("B", "Beta task", app.GroupReady),
		simpleTask("C", "Gamma task", app.GroupNeedsYou),
	}

	t.Run("enter right and l open the task", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			key  tea.KeyPressMsg
		}{
			{name: "enter", key: keyCode(tea.KeyEnter)},
			{name: "right", key: keyCode(tea.KeyRight)},
			{name: "l", key: keyText('l')},
		} {
			t.Run(tc.name, func(t *testing.T) {
				l := newTestList(t, 80, tasks)
				l.update(keyCode(tea.KeyDown))
				require.Equal(t, "C", l.cursorID)

				cmd := l.update(tc.key)

				require.NotNil(t, cmd)
				assert.Equal(t, openTaskMsg{id: "C"}, cmd())
			})
		}
	})

	t.Run("esc goes back to the same cursor and filter", func(t *testing.T) {
		m := newRoot(context.Background(), "/project/pear-asdlc", app.NewTaskList("/project/pear-asdlc"), newStyles(false))
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		m.Update(readMsg{tasks: tasks, at: testNow})
		l := m.topScreen().(*listScreen)
		m.Update(keyText('/'))
		for _, r := range "Beta" {
			m.Update(keyText(r))
		}
		m.Update(keyCode(tea.KeyEnter))
		require.Equal(t, "Beta", l.filterText)
		require.Equal(t, "B", l.cursorID)

		_, cmd := m.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		m.Update(cmd())
		require.Len(t, m.screens, 2)

		m.Update(keyCode(tea.KeyEsc))
		require.Len(t, m.screens, 1)
		assert.Equal(t, l, m.topScreen())
		assert.Equal(t, "B", l.cursorID)
		assert.Equal(t, "Beta", l.filterText)
	})

	t.Run("w opens the next task", func(t *testing.T) {
		l := newTestList(t, 80, tasks)
		l.update(keyCode(tea.KeyDown))
		require.Equal(t, "C", l.cursorID)

		cmd := l.update(keyText('w'))
		require.NotNil(t, cmd)
		assert.Equal(t, openTaskMsg{id: "C"}, cmd())

		l.update(keyCode(tea.KeyDown))
		require.Equal(t, "B", l.cursorID)
		cmd = l.update(keyText('w'))
		require.NotNil(t, cmd)
		assert.Equal(t, openTaskMsg{id: "A"}, cmd())
	})
}
