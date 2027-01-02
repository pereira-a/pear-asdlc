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
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

func overviewWithWorktree() app.Overview {
	ov := overviewPR()
	ov.Worktree = app.Worktree{
		Path: "/home/me/.local/share/pear/worktrees/pear-asdlc-3f9a1c20/M9",
		Name: "~/.local/share/pear/worktrees/pear-asdlc-3f9a1c20/M9",
	}
	return ov
}

func preparingOverview() app.Overview {
	ov := overviewPlan()
	ov.State = "preparing the worktree"
	ov.Symbol = pipeline.StateRunning
	ov.Detail = ""
	ov.Gate = ""
	ov.Choices = nil
	ov.Needs = nil
	ov.NeedTitle = ""
	ov.NeedTotal = 0
	ov.More = 0
	ov.Worktree = overviewWithWorktree().Worktree
	return ov
}

func listPreparingTasks(now time.Time) []app.TaskSummary {
	tasks := runStateListTasks(now)
	for i := range tasks {
		if tasks[i].Group == app.GroupRunning {
			tasks[i].Phase = ""
			tasks[i].Need = "preparing the worktree"
			tasks[i].Phases = phaseStatuses(
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateNotStarted, pipeline.StateNotStarted,
			)
		}
	}
	return tasks
}

func newWorktreeOverviewRoot(t *testing.T, width, height int, ov app.Overview, open, hasSize bool, size int64, cursor string) *rootModel {
	t.Helper()
	m := newTestOverviewRoot(t, width, height, ov, newStyles(true))
	s := m.topScreen().(*overviewScreen)
	s.worktreeOpen = open
	s.worktreeHasSize = hasSize
	s.worktreeSize = size
	s.worktreeCounting = false
	s.worktreeCountPath = ov.Worktree.Path
	s.worktreeCountedAt = time.Now()
	if cursor != "" {
		selectOverviewRow(t, s, cursor)
	}
	return m
}

func TestWorktreeScreens(t *testing.T) {
	const size = int64(312 * 1024 * 1024)
	cases := []struct {
		name   string
		width  int
		height int
		file   string
		root   func(*testing.T, int, int) *rootModel
	}{
		{
			name: "closed 120 by 34", width: 120, height: 34, file: "overview-worktree-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newWorktreeOverviewRoot(t, width, height, overviewWithWorktree(), false, true, size, "")
			},
		},
		{
			name: "closed 80 by 24", width: 80, height: 24, file: "overview-worktree-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newWorktreeOverviewRoot(t, width, height, overviewWithWorktree(), false, true, size, "")
			},
		},
		{
			name: "open 120 by 34", width: 120, height: 34, file: "overview-worktree-open-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newWorktreeOverviewRoot(t, width, height, overviewWithWorktree(), true, true, size, idWorktree)
			},
		},
		{
			name: "open 80 by 24", width: 80, height: 24, file: "overview-worktree-open-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newWorktreeOverviewRoot(t, width, height, overviewWithWorktree(), true, true, size, idWorktree)
			},
		},
		{
			name: "preparing 120 by 34", width: 120, height: 34, file: "overview-preparing-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newWorktreeOverviewRoot(t, width, height, preparingOverview(), false, false, 0, "")
			},
		},
		{
			name: "preparing 80 by 24", width: 80, height: 24, file: "overview-preparing-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newWorktreeOverviewRoot(t, width, height, preparingOverview(), false, false, 0, "")
			},
		},
		{
			name: "list preparing 120 by 34", width: 120, height: 34, file: "list-preparing-120x34.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestRoot(t, width, height, listPreparingTasks(testNow), testNow)
			},
		},
		{
			name: "list preparing 80 by 24", width: 80, height: 24, file: "list-preparing-80x24.txt",
			root: func(t *testing.T, width, height int) *rootModel {
				return newTestRoot(t, width, height, listPreparingTasks(testNow), testNow)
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

func TestWorktreeKeys(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	s := newTestOverviewScreen(80, 24, overviewWithWorktree(), false)
	selectOverviewRow(t, s, idWorktree)
	assert.False(t, s.worktreeOpen)
	s.handleKey(keyCode(tea.KeyEnter))
	assert.True(t, s.worktreeOpen)

	selectOverviewRow(t, s, idWorktreeFolder)
	s.handleKey(keyCode(tea.KeyLeft))
	assert.False(t, s.worktreeOpen)
	assert.Equal(t, idWorktree, s.currentRow().id)

	s.handleKey(keyCode(tea.KeyRight))
	assert.True(t, s.worktreeOpen)
	selectOverviewRow(t, s, idWorktree)
	s.handleKey(keyCode(tea.KeyEnter))
	assert.False(t, s.worktreeOpen)

	s.handleKey(keyCode(tea.KeyRight))
	assert.True(t, s.worktreeOpen)
	selectOverviewRow(t, s, idWorktree)
	assert.NotNil(t, s.handleKey(keyText('o')))
	selectOverviewRow(t, s, idWorktreeFolder)
	assert.NotNil(t, s.handleKey(keyText('o')))

	plain := newTestOverviewScreen(80, 24, overviewPlan(), false)
	for _, row := range plain.rows() {
		assert.NotEqual(t, idWorktree, row.id)
	}
}

func TestWorktreeLongPathAt80(t *testing.T) {
	ov := overviewWithWorktree()
	ov.Worktree.Path = "/home/me/" + strings.Repeat("long-folder/", 12) + "M9"
	ov.Worktree.Name = "~/" + strings.Repeat("long-folder/", 12) + "M9"
	s := newTestOverviewScreen(80, 24, ov, false)
	s.worktreeOpen = true
	s.worktreeCountedAt = time.Now()
	s.worktreeCountPath = ov.Worktree.Path
	s.keepCursor()

	body := ansi.Strip(s.view(80, 60))
	compact := strings.Join(strings.Fields(body), "")
	assert.Contains(t, compact, ov.Worktree.Name)
	for line := range strings.SplitSeq(body, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80)
	}
}

func TestOverviewShowsRetryMessageAt80(t *testing.T) {
	ov := failedOverview()
	ov.State = "failed: setup command: ./setup.sh ended with exit code 3\nLog: /project/.agents/work/M11/logs/setup.log Run pear run M11 <spec> to try again."
	body := overviewContent(t, 80, 24, ov)
	compact := strings.Join(strings.Fields(strings.ReplaceAll(body, "┃", " ")), " ")
	assert.Contains(t, compact, "Run pear run M11 <spec> to try again.")
	for line := range strings.SplitSeq(body, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80)
	}
}

func TestWorktreeSizeCommand(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), make([]byte, 4096), 0o644))
	ov := overviewWithWorktree()
	ov.Worktree.Path = dir
	ov.Worktree.Name = worktree.DisplayPath(dir)
	s := newOverviewScreen(context.Background(), "/project", "M9", newStyles(false))
	s.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	cmd := s.update(overviewMsg{owner: s, ov: ov})
	require.NotNil(t, cmd)
	assert.Nil(t, s.startWorktreeCount(), "no second count while one runs")
	msg := cmd()
	sizeMsg, ok := msg.(worktreeSizeMsg)
	require.True(t, ok)
	want, err := worktree.Size(dir)
	require.NoError(t, err)
	assert.Equal(t, want, sizeMsg.size)
	s.update(sizeMsg)
	assert.True(t, s.worktreeHasSize)
	assert.Equal(t, want, s.worktreeSize)
	assert.Nil(t, s.startWorktreeCount(), "no new count within a minute")
	s.worktreeCountedAt = time.Now().Add(-2 * time.Minute)
	assert.NotNil(t, s.startWorktreeCount())

	t.Run("folder gone", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(dir))
		size, err := worktree.Size(dir)
		require.NoError(t, err)
		assert.Zero(t, size)
	})
}

func TestWorktreeSizeCountsAgainAfterPreparing(t *testing.T) {
	dir := t.TempDir()
	ov := overviewWithWorktree()
	ov.Worktree.Path = dir
	ov.Worktree.Name = worktree.DisplayPath(dir)
	ov.State = "preparing the worktree"
	ov.Symbol = pipeline.StateRunning
	s := newOverviewScreen(context.Background(), "/project", "M9", newStyles(false))
	s.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	cmd := s.update(overviewMsg{owner: s, ov: ov})
	require.NotNil(t, cmd)
	msg := cmd()
	s.update(msg)
	require.True(t, s.worktreeHasSize)

	next := ov
	next.State = "plan running"
	cmd = s.update(overviewMsg{owner: s, ov: next})

	require.NotNil(t, cmd, "count again when preparing ends")
	assert.False(t, s.worktreeHasSize)
	sizeMsg, ok := cmd().(worktreeSizeMsg)
	require.True(t, ok)
	assert.Equal(t, dir, sizeMsg.path)
}
