package tui

import (
	"context"
	"os"
	"path/filepath"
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

func phaseStatuses(states ...pipeline.State) []pipeline.PhaseStatus {
	phases := artifact.Phases()
	out := make([]pipeline.PhaseStatus, 0, len(states))
	for i, state := range states {
		out = append(out, pipeline.PhaseStatus{Phase: phases[i], State: state})
	}
	return out
}

func allDone() []pipeline.PhaseStatus {
	return phaseStatuses(
		pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
		pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
	)
}

func sampleTasks(now time.Time) []app.TaskSummary {
	tasks := []app.TaskSummary{
		{
			ID: "M11", Title: "Markdown with goldmark", Group: app.GroupNeedsYou,
			Phase: artifact.PhasePlan,
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNeedsReview,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			),
			Gate: pipeline.GatePlanReview, Need: "plan review, 7 decisions",
			Changed: now.Add(-4 * time.Minute),
		},
		{
			ID: "show-cost", Title: "Show what each run costs", Group: app.GroupNeedsYou,
			Phase: artifact.PhasePR,
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNotStarted,
			),
			Gate: pipeline.GateFinalReview, Need: "your review",
			Changed: now.Add(-5 * time.Minute),
		},
		{
			ID: "M9", Title: "Headless PR phase", Group: app.GroupNeedsYou,
			Phase: artifact.PhasePR,
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNeedsReview,
			),
			Gate: pipeline.GatePRReview, Need: "approve pull request",
			Changed: now.Add(-18 * time.Minute),
		},
		{
			ID: "pear-approve", Title: "Approve a plan without pear run", Group: app.GroupNeedsYou,
			Phase: artifact.PhaseIngest,
			Phases: phaseStatuses(
				pipeline.StateBlocked, pipeline.StateNotStarted, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			),
			Gate: pipeline.GateQuestions, Need: "ingest, 2 questions",
			Changed: now.Add(-time.Hour),
		},
		{
			ID: "gate-tables", Title: "Same table layout in every phase", Group: app.GroupNeedsYou,
			Phase: artifact.PhaseImplement,
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateFailed, pipeline.StateNotStarted, pipeline.StateNotStarted,
			),
			Gate: pipeline.GateFailed, Need: "implement failed",
			Changed: now.Add(-2 * time.Hour),
		},
		{
			ID: "broken-plan", Title: "Plan with invalid data", Group: app.GroupFailed,
			Phase: artifact.PhasePlan, Phases: nil,
			Need: "cannot read plan.md", Changed: now.Add(-3 * time.Hour),
		},
		{
			ID: "pear-list", Title: "List all tasks with their state", Group: app.GroupReady,
			Phase: artifact.PhasePlan,
			Phases: phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			),
			Need: "plan is next", Changed: now.Add(-24 * time.Hour),
		},
	}
	for i := 1; i <= 6; i++ {
		tasks = append(tasks, app.TaskSummary{
			ID: "done-" + string(rune('0'+i)), Title: "Done task", Group: app.GroupDone,
			Phase: artifact.PhasePR, Phases: allDone(), Need: "pull request open",
			Changed: now.Add(-time.Duration(24+i) * time.Hour),
		})
	}
	return tasks
}

func newTestRoot(t *testing.T, width, height int, tasks []app.TaskSummary, now time.Time) *rootModel {
	t.Helper()
	m := newRoot(context.Background(), "/project/pear-asdlc", app.NewTaskList("/project/pear-asdlc"), newStyles(true))
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.Update(readMsg{tasks: tasks, at: now})
	return m
}

func keyText(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func keyCode(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func trimmedLines(text string) []string {
	text = strings.TrimSuffix(text, "\n")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

func readScreen(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return trimmedLines(string(data))
}

func TestListScreens(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("80 by 24", func(t *testing.T) {
		m := newTestRoot(t, 80, 24, sampleTasks(now), now)

		got := trimmedLines(ansi.Strip(m.View().Content))

		assert.Equal(t, readScreen(t, "list-80x24.txt"), got)
	})

	t.Run("120 by 34", func(t *testing.T) {
		m := newTestRoot(t, 120, 34, sampleTasks(now), now)

		got := trimmedLines(ansi.Strip(m.View().Content))

		assert.Equal(t, readScreen(t, "list-120x34.txt"), got)
	})

	t.Run("keys dialog at 80 by 24", func(t *testing.T) {
		m := newTestRoot(t, 80, 24, sampleTasks(now), now)
		m.Update(keyText('?'))

		got := trimmedLines(ansi.Strip(m.View().Content))

		assert.Equal(t, readScreen(t, "keys-80x24.txt"), got)
	})
}
