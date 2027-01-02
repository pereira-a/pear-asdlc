package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func runStateListTasks(now time.Time) []app.TaskSummary {
	tasks := sampleTasks(now)
	running := app.TaskSummary{
		ID: "scope-additions", Title: "Scope additions in the plan", Group: app.GroupRunning,
		Phase: artifact.PhaseImplement, Need: "implement",
		Start: now.Add(-(2*time.Minute + 41*time.Second)),
		Phases: phaseStatuses(
			pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
			pipeline.StateRunning, pipeline.StateNotStarted, pipeline.StateNotStarted,
		),
		Changed: now,
	}
	readyAt := 0
	for i, task := range tasks {
		if task.ID == "pear-list" {
			readyAt = i
			break
		}
	}
	out := make([]app.TaskSummary, 0, len(tasks)+1)
	out = append(out, tasks[:readyAt]...)
	out = append(out, running)
	out = append(out, tasks[readyAt:]...)
	return out
}

func runningOverview() app.Overview {
	return app.Overview{
		ID:      "scope-additions",
		Title:   "Scope additions in the plan",
		State:   "implement running",
		Detail:  "9 of 14 steps",
		Symbol:  pipeline.StateRunning,
		Current: artifact.PhaseImplement,
		Phases: []app.PhaseResult{
			overviewPhase(artifact.PhaseIngest, 1, pipeline.StateDone, "7 criteria"),
			overviewPhase(artifact.PhaseResearch, 1, pipeline.StateDone, "5 constraints"),
			overviewPhase(artifact.PhasePlan, 2, pipeline.StateDone, "approved · 3 phases · 14 steps"),
			overviewPhase(artifact.PhaseImplement, 1, pipeline.StateRunning, "9 of 14 steps · 2 commits"),
			overviewPhase(artifact.PhaseVerify, 0, pipeline.StateNotStarted, "not started"),
			overviewPhase(artifact.PhasePR, 0, pipeline.StateNotStarted, "not started"),
		},
		Changes: app.Changes{
			Branch: "feat/scope-additions", Base: "main-cli", Commits: 2,
		},
		Spec: app.Spec{Path: "/project/pear-asdlc/specs/scope-additions.md", Name: "specs/scope-additions.md"},
	}
}

func failedOverview() app.Overview {
	ov := overviewPlan()
	ov.State = "plan failed: pi did not change plan.md"
	ov.Symbol = pipeline.StateFailed
	ov.Log = ".agents/work/M11/logs/plan-20270102T091203.120Z.jsonl"
	ov.Phases[2] = overviewPhase(artifact.PhasePlan, 1, pipeline.StateFailed, "7 open decisions · 5 phases · 26 steps")
	return ov
}

func interruptedOverview() app.Overview {
	ov := overviewPlan()
	ov.Interrupted = true
	return ov
}

func TestRunStateScreens(t *testing.T) {
	now := testNow
	cases := []struct {
		name   string
		width  int
		height int
		file   string
		root   func(*testing.T, int, int) *rootModel
	}{
		{
			name: "list 120 by 34", width: 120, height: 34, file: "list-runstate-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestRoot(t, width, height, runStateListTasks(now), now)
			},
		},
		{
			name: "list 80 by 24", width: 80, height: 24, file: "list-runstate-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestRoot(t, width, height, runStateListTasks(now), now)
			},
		},
		{
			name: "overview running 120 by 34", width: 120, height: 34, file: "overview-running-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestOverviewRoot(t, width, height, runningOverview(), newStyles(true))
			},
		},
		{
			name: "overview running 80 by 24", width: 80, height: 24, file: "overview-running-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestOverviewRoot(t, width, height, runningOverview(), newStyles(true))
			},
		},
		{
			name: "overview failed 120 by 34", width: 120, height: 34, file: "overview-failed-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestOverviewRoot(t, width, height, failedOverview(), newStyles(true))
			},
		},
		{
			name: "overview failed 80 by 24", width: 80, height: 24, file: "overview-failed-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestOverviewRoot(t, width, height, failedOverview(), newStyles(true))
			},
		},
		{
			name: "overview interrupted 120 by 34", width: 120, height: 34, file: "overview-interrupted-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestOverviewRoot(t, width, height, interruptedOverview(), newStyles(true))
			},
		},
		{
			name: "overview interrupted 80 by 24", width: 80, height: 24, file: "overview-interrupted-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestOverviewRoot(t, width, height, interruptedOverview(), newStyles(true))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.root(t, tc.width, tc.height)
			got := trimmedLines(ansi.Strip(m.View().Content))
			assert.Equal(t, readScreen(t, tc.file), got)
		})
	}
}

func TestOverviewRunningScreenParts(t *testing.T) {
	ov := runningOverview()
	body := ansi.Strip(overviewContent(t, 80, 24, ov))
	assert.Contains(t, body, "● implement running")
	assert.Contains(t, body, "9 of 14 steps")
	assert.Contains(t, body, "●  implement")
	assert.NotContains(t, body, "give feedback with")
	assert.NotContains(t, body, "You decide")
	assert.NotContains(t, body, "What needs you")
	assert.NotContains(t, body, "needs your review")
	screen := newTestOverviewScreen(80, 24, ov, false)
	assert.Contains(t, screen.phaseLine(overviewSelected), "4●implement")
	screen120 := newTestOverviewScreen(120, 34, ov, false)
	sidebar := strings.Join(screen120.sidebarLines(overviewSelected), "\n")
	assert.Contains(t, sidebar, "● implement")
}

func TestOverviewFailedScreenParts(t *testing.T) {
	body := ansi.Strip(overviewContent(t, 80, 26, failedOverview()))
	assert.Contains(t, body, "✗ plan failed: pi did not change plan.md")
	assert.Contains(t, body, "Log  .agents/work/M11/logs/plan-20270102T091203.120Z.jsonl")
	assert.Contains(t, body, "approve")
	assert.Contains(t, body, "give feedback with pear-plan")
}

func TestOverviewInterruptedScreenParts(t *testing.T) {
	body := ansi.Strip(overviewContent(t, 80, 26, interruptedOverview()))
	assert.Contains(t, body, "The last session was interrupted.")
	assert.Contains(t, body, "plan needs your review, 7 decisions")
}

func TestTopLineCounts(t *testing.T) {
	m := newTestRoot(t, 80, 24, runStateListTasks(testNow), testNow)
	raw := m.View().Content
	plain := ansi.Strip(raw)
	line, _, _ := strings.Cut(plain, "\n")
	assert.Contains(t, line, "◆ 5 need you  ● 1 running  ✗ 1 failed")
	assert.Regexp(t, "\x1b\\[[0-9;]*36[;m]● 1 running", raw)
	assert.Regexp(t, "\x1b\\[[0-9;]*31[;m]✗ 1 failed", raw)
}

func TestOverviewFailedLogAlignsWithDetail(t *testing.T) {
	for _, width := range []int{80, 120} {
		body := ansi.Strip(overviewContent(t, width, 34, failedOverview()))
		logCol, detailCol := -1, -1
		for line := range strings.SplitSeq(body, "\n") {
			if idx := strings.Index(line, "Log  "); idx >= 0 {
				logCol = idx
			}
			if idx := strings.Index(line, "7 open decisions"); idx >= 0 && detailCol < 0 {
				detailCol = idx
			}
		}
		require.NotEqual(t, -1, logCol)
		require.NotEqual(t, -1, detailCol)
		assert.Equal(t, detailCol, logCol, "width %d", width)
	}
}

func TestTopLineKeepsGapBeforeCounts(t *testing.T) {
	m := newTestRoot(t, 80, 24, runStateListTasks(testNow), testNow)
	m.screens = []screen{&stubScreen{h: header{task: "add-order-retry-database"}}}
	line, _, _ := strings.Cut(ansi.Strip(m.View().Content), "\n")
	assert.Regexp(t, `  ◆ 5 need you  ● 1 running  ✗ 1 failed$`, line)
	assert.LessOrEqual(t, ansi.StringWidth(line), 80)

	m.screens = []screen{&stubScreen{h: header{task: "M9", file: "specs/" + strings.Repeat("very-long-", 8) + "spec.md"}}}
	line, _, _ = strings.Cut(ansi.Strip(m.View().Content), "\n")
	assert.Regexp(t, `  ◆ 5 need you  ● 1 running  ✗ 1 failed$`, line)
	assert.LessOrEqual(t, ansi.StringWidth(line), 80)
}
