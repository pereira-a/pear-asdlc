package tui

import (
	"fmt"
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

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{d: 0, want: "0s"},
		{d: 41 * time.Second, want: "41s"},
		{d: 2*time.Minute + 41*time.Second, want: "2m 41s"},
		{d: time.Hour + 2*time.Minute + 5*time.Second, want: "1h 02m"},
		{d: -time.Second, want: "0s"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, formatDuration(tc.d))
	}
}

func runStateTasks(now time.Time) []app.TaskSummary {
	return []app.TaskSummary{
		{
			ID: "run-task", Title: "Running task", Group: app.GroupRunning,
			Phase: artifact.PhaseImplement, Need: "implement",
			Start: now.Add(-(2*time.Minute + 41*time.Second)),
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateRunning, pipeline.StateNotStarted, pipeline.StateNotStarted,
			),
			Changed: now,
		},
		{
			ID: "fail-task", Title: "Failed task", Group: app.GroupFailed,
			Phase: artifact.PhaseImplement, Need: "implement failed: pi did not change implement.md",
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateFailed, pipeline.StateNotStarted, pipeline.StateNotStarted,
			),
			Changed: now.Add(-time.Minute),
		},
	}
}

func TestListShowsRunningAndFailedRows(t *testing.T) {
	for _, width := range []int{80, 120} {
		t.Run(fmt.Sprintf("%d", width), func(t *testing.T) {
			l := newListScreen(newStyles(true))
			l.update(tea.WindowSizeMsg{Width: width, Height: 24})
			l.update(tasksMsg{tasks: runStateTasks(testNow), now: testNow})

			out := l.view(width, 19)
			plain := ansi.Strip(out)

			assert.Contains(t, plain, "Failed  1")
			assert.Contains(t, plain, "Running  1")
			assert.Contains(t, plain, "implement 2m 41s")
			assert.Contains(t, plain, "implement failed: pi")
			assert.Contains(t, plain, "…")
			assert.Less(t, strings.Index(plain, "Failed  1"), strings.Index(plain, "Running  1"))
			assert.Less(t, strings.Index(plain, "Running  1"), strings.Index(plain, "run-task"))
			assert.Regexp(t, "\x1b\\[[0-9;]*31[;m]", out, "the failed row is red")
			assert.Contains(t, out, "\x1b[36m", "the running symbol is cyan")
			for line := range strings.SplitSeq(plain, "\n") {
				assert.LessOrEqual(t, ansi.StringWidth(line), width)
			}
		})
	}
}

func TestListRunningSymbolUsesCyan(t *testing.T) {
	st := newStyles(true)
	symbol, style := st.symbolFor(pipeline.StateRunning)
	assert.Equal(t, "●", symbol)
	assert.Contains(t, style.Render(symbol), "\x1b[36m")
}

func TestNextTaskSkipsRunningTask(t *testing.T) {
	tasks := []app.TaskSummary{
		{ID: "run-task", Title: "Running", Group: app.GroupRunning},
		{ID: "need-task", Title: "Needs you", Group: app.GroupNeedsYou},
	}
	got, notice := nextTask(tasks, "", true)
	require.Empty(t, notice)
	assert.Equal(t, "need-task", got.ID)

	onlyRunning := tasks[:1]
	_, notice = nextTask(onlyRunning, "", true)
	assert.Equal(t, noticeNoTask, notice)

	l := newListScreen(newStyles(false))
	l.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	l.update(tasksMsg{tasks: onlyRunning, now: testNow})
	cmd := l.update(keyText('w'))
	require.NotNil(t, cmd)
	assert.Equal(t, noticeNoTask, cmd().(noticeMsg).text)
}

func TestListWithoutTimeHasEmptyAge(t *testing.T) {
	tasks := []app.TaskSummary{{
		ID: "no-time", Title: "No time", Group: app.GroupReady,
		Phase: artifact.PhaseIngest, Need: "ingest is next",
		Phases: phaseStatuses(
			pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
		),
	}}
	for _, width := range []int{80, 120} {
		l := newListScreen(newStyles(false))
		l.update(tea.WindowSizeMsg{Width: width, Height: 24})
		l.update(tasksMsg{tasks: tasks, now: testNow})
		plain := ansi.Strip(l.view(width, 19))
		assert.NotContains(t, plain, "106")
		assert.NotContains(t, plain, "now")
		for line := range strings.SplitSeq(plain, "\n") {
			if strings.Contains(line, "no-time") {
				assert.Equal(t, strings.TrimRight(line, " "), strings.TrimSuffix(strings.TrimRight(line, " "), "    "))
				assert.NotContains(t, line, "106")
			}
		}
	}
}
