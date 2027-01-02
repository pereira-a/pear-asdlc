package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func overviewPhase(phase artifact.Phase, version int, state pipeline.State, result string) app.PhaseResult {
	var out app.PhaseResult
	out.Phase = phase
	out.Version = version
	out.State = state
	out.Result = result
	return out
}

func overviewPR() app.Overview {
	return app.Overview{
		ID:      "M9",
		Title:   "Headless PR phase",
		State:   "pr needs your approval",
		Detail:  "prepared, not open yet",
		Symbol:  pipeline.StateNeedsReview,
		Gate:    pipeline.GatePRReview,
		Current: artifact.PhasePR,
		Choices: []string{"approve", "give feedback with pear-pr"},
		Phases: []app.PhaseResult{
			overviewPhase(artifact.PhaseIngest, 3, pipeline.StateDone, "2 assumptions"),
			overviewPhase(artifact.PhaseResearch, 2, pipeline.StateDone, "done"),
			overviewPhase(artifact.PhasePlan, 4, pipeline.StateDone, "approved · 6 phases · 48 steps"),
			overviewPhase(artifact.PhaseImplement, 3, pipeline.StateDone, "48 of 48 steps · 7 commits · gate passes"),
			overviewPhase(artifact.PhaseVerify, 3, pipeline.StateDone, "GO · 12 of 12 criteria met · 7 notes"),
			overviewPhase(artifact.PhasePR, 1, pipeline.StateNeedsReview, "prepared, not open yet"),
		},
		Changes: app.Changes{
			Branch: "feat/m9", Base: "main-cli", Commits: 7,
			Size: git.DiffSize{Files: 34, Added: 2566, Removed: 148}, PullRequest: true,
		},
		Spec: app.Spec{Path: "/project/pear-asdlc/specs/M9.md", Name: "specs/M9.md"},
	}
}

func overviewPlan() app.Overview {
	return app.Overview{
		ID:        "M11",
		Title:     "Markdown with goldmark",
		State:     "plan needs your review, 7 decisions",
		Detail:    "7 open decisions · 5 phases · 26 steps",
		Symbol:    pipeline.StateNeedsReview,
		Gate:      pipeline.GatePlanReview,
		Current:   artifact.PhasePlan,
		NeedTitle: "What needs you",
		Choices:   []string{"approve", "give feedback with pear-plan"},
		Needs: []app.NeedItem{
			{ID: "DR-1", Text: "What does pear show for a table without rows? (Q-2)"},
			{ID: "DR-2", Text: "Do you accept the differences of the task?"},
			{ID: "DR-3", Text: "Do you accept the differences that the task does not list?"},
			{ID: "DR-4", Text: "What occurs if the title in pr.md is not exactly one code span?"},
			{ID: "DR-5", Text: "How does the baseline check run? (Q-1, RQ-2)"},
		},
		NeedTotal: 7,
		More:      2,
		Phases: []app.PhaseResult{
			overviewPhase(artifact.PhaseIngest, 2, pipeline.StateDone, "3 assumptions"),
			overviewPhase(artifact.PhaseResearch, 2, pipeline.StateDone, "done"),
			overviewPhase(artifact.PhasePlan, 1, pipeline.StateNeedsReview, "7 open decisions · 5 phases · 26 steps"),
			overviewPhase(artifact.PhaseImplement, 0, pipeline.StateNotStarted, "not started"),
			overviewPhase(artifact.PhaseVerify, 0, pipeline.StateNotStarted, "not started"),
			overviewPhase(artifact.PhasePR, 0, pipeline.StateNotStarted, "not started"),
		},
		Spec: app.Spec{Path: "/project/pear-asdlc/specs/M11.md", Name: "specs/M11.md"},
	}
}

func newTestOverviewScreen(width, height int, ov app.Overview, color bool) *overviewScreen {
	s := newOverviewScreen(context.Background(), "/project/pear-asdlc", ov.ID, newStyles(color))
	s.update(tea.WindowSizeMsg{Width: width, Height: height})
	s.tasks = sampleTasks(testNow)
	s.now = testNow
	s.update(overviewMsg{owner: s, ov: ov})
	return s
}

func newTestOverviewRoot(t *testing.T, width, height int, ov app.Overview, st styles) *rootModel {
	t.Helper()
	now := testNow
	m := newRoot(context.Background(), "/project/pear-asdlc", app.NewTaskList("/project/pear-asdlc"), st)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.Update(readMsg{tasks: sampleTasks(now), at: now})
	s := newTestOverviewScreen(width, height, ov, st.color)
	m.screens = append(m.screens, s)
	return m
}

func overviewContent(t *testing.T, width, height int, ov app.Overview) string {
	t.Helper()
	s := newTestOverviewScreen(width, height, ov, false)
	h := s.bodyHeight()
	return ansi.Strip(s.view(width, h))
}

func TestOverviewScreens(t *testing.T) {
	cases := []struct {
		name   string
		width  int
		height int
		file   string
		ov     app.Overview
	}{
		{name: "pr 120 by 34", width: 120, height: 34, file: "overview-pr-120x34.txt", ov: overviewPR()},
		{name: "pr 80 by 24", width: 80, height: 24, file: "overview-pr-80x24.txt", ov: overviewPR()},
		{name: "plan 120 by 34", width: 120, height: 34, file: "overview-plan-120x34.txt", ov: overviewPlan()},
		{name: "plan 80 by 24", width: 80, height: 24, file: "overview-plan-80x24.txt", ov: overviewPlan()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestOverviewRoot(t, tc.width, tc.height, tc.ov, newStyles(true))

			got := trimmedLines(ansi.Strip(m.View().Content))

			assert.Equal(t, readScreen(t, tc.file), got)
		})
	}
}

func overviewFull() app.Overview {
	ov := overviewPlan()
	ov.Notice = "The spec changed. These phases run again: ingest, research, plan."
	ov.Link = "https://example.com/pull/1"
	ov.Choices = []string{
		"open the pull request", "verify again",
		"give feedback with pear-implement", "give feedback with pear-plan",
		"give feedback with pear-ingest",
	}
	ov.Needs = []app.NeedItem{
		{ID: "DR-1", Text: "First item"},
		{ID: "DR-2", Text: "Second item"},
	}
	ov.NeedTotal = 9
	ov.More = 7
	ov.Changes = app.Changes{
		Branch: "feat/m9", Base: "main-cli", Commits: 2,
		Size:    git.DiffSize{Files: 2, Added: 10, Removed: 3},
		Problem: "git problem",
	}
	ov.Spec = app.Spec{Path: "/project/pear-asdlc/specs/M9.md", Name: "specs/M9.md"}
	ov.NotCompared = "the source is not a file"
	return ov
}

func TestOverviewRows(t *testing.T) {
	t.Run("notice", func(t *testing.T) {
		ov := overviewPR()
		ov.Notice = "The spec changed. These phases run again: ingest, research, plan."
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, "   The spec changed. These phases run again: ingest, research, plan.")
	})

	t.Run("link", func(t *testing.T) {
		ov := overviewPR()
		ov.Link = "https://example.com/pull/1"
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, "   https://example.com/pull/1")
	})

	t.Run("no commits", func(t *testing.T) {
		ov := overviewPR()
		ov.Changes = app.Changes{Branch: "feat/m9"}
		body := overviewContent(t, 120, 34, ov)
		assert.Contains(t, body, " Changes  feat/m9")
		assert.Contains(t, body, "   This task has no commits yet.")
		assert.Contains(t, body, " c Commits          none")
	})

	t.Run("missing branch", func(t *testing.T) {
		ov := overviewPR()
		ov.Changes = app.Changes{Branch: "feat/m9", Missing: true}
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, " Changes  feat/m9")
		assert.Contains(t, body, "   The branch feat/m9 does not exist.")
	})

	t.Run("problem", func(t *testing.T) {
		ov := overviewPR()
		ov.Changes.Problem = "git diff failed"
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, "   git diff failed")
	})

	t.Run("one commit", func(t *testing.T) {
		ov := overviewPR()
		ov.Changes = app.Changes{Branch: "feat/m9", Commits: 1}
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, "   1 commit")
	})

	t.Run("commit that is not verified", func(t *testing.T) {
		ov := overviewPR()
		ov.NeedTitle = "Commits that are not verified"
		ov.Needs = []app.NeedItem{{ID: "bbbbbbb", Text: "two (you)"}}
		ov.NeedTotal = 1
		ov.More = 0
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, " Commits that are not verified  1")
		assert.Contains(t, body, "   bbbbbbb  two (you)")
	})

	t.Run("out of date phase", func(t *testing.T) {
		ov := overviewPR()
		ov.Phases[4] = overviewPhase(artifact.PhaseVerify, 3, pipeline.StateOutOfDate,
			"out of date: the task spec differs from spec.md")
		body := overviewContent(t, 120, 34, ov)
		assert.Contains(t, body, "out of date: the task spec differs from spec.md")
		assert.Contains(t, body, "↻")
	})

	t.Run("five choices at 80 columns", func(t *testing.T) {
		ov := overviewPR()
		ov.Choices = []string{
			"open the pull request", "verify again",
			"give feedback with pear-implement", "give feedback with pear-plan",
			"give feedback with pear-ingest",
		}
		body := overviewContent(t, 80, 24, ov)
		for _, choice := range ov.Choices {
			assert.Contains(t, body, choice)
		}
		for line := range strings.SplitSeq(body, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 80)
		}
	})
}

func TestOverviewLongText(t *testing.T) {
	t.Run("notice breaks at spaces", func(t *testing.T) {
		ov := overviewPR()
		ov.Notice = "The spec changed. These phases run again: ingest, research, plan, implement, verify, pr."
		body := overviewContent(t, 80, 24, ov)
		assert.Contains(t, body, "implement,")
		assert.Contains(t, body, "verify, pr.")
		for line := range strings.SplitSeq(body, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 80)
		}
	})

	t.Run("detail link problem and not compared break at spaces", func(t *testing.T) {
		ov := overviewFull()
		ov.Detail = "7 open decisions · " + strings.Repeat("more detail ", 12) + "end-detail"
		ov.Link = "https://example.com/" + strings.Repeat("part-", 16) + "end-link"
		ov.Changes.Problem = "git diff failed: " + strings.Repeat("reason ", 14) + "end-problem"
		ov.NotCompared = "the source is not a file: " + strings.Repeat("reason ", 14) + "end-notcompared"
		body := overviewContent(t, 80, 60, ov)
		for _, want := range []string{"end-detail", "end-link", "end-problem", "end-notcompared"} {
			assert.Contains(t, body, want)
		}
		for line := range strings.SplitSeq(body, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 80)
		}
	})

	t.Run("unreadable state breaks at the edge", func(t *testing.T) {
		one := `cannot read implement.md: field "base_commit": invalid value "HEAD~1", want 7`
		two := one + `, and cannot read verify.md: field "verdict": invalid value "MAYBE", want GO`
		for _, tc := range []struct {
			name   string
			width  int
			height int
			state  string
			last   string
		}{
			{name: "80 columns", width: 80, height: 24, state: one, last: "want 7"},
			{name: "120 columns with two problems", width: 120, height: 34, state: two, last: "want GO"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ov := app.Overview{
					ID: "M9", Title: "Headless PR phase", State: tc.state,
					Symbol: pipeline.StateFailed, Broken: "implement.md",
					Spec: app.Spec{Path: "/project/pear-asdlc/specs/M9.md", Name: "specs/M9.md"},
				}
				body := overviewContent(t, tc.width, tc.height, ov)
				assert.Contains(t, body, "cannot read implement.md:")
				assert.Contains(t, body, tc.last)
				for line := range strings.SplitSeq(body, "\n") {
					assert.LessOrEqual(t, ansi.StringWidth(line), tc.width)
				}
			})
		}
	})

	t.Run("item is one line cut at the edge", func(t *testing.T) {
		ov := overviewPlan()
		ov.Needs[0].Text = strings.Repeat("word ", 30) + "end-item"
		body := overviewContent(t, 80, 60, ov)
		assert.Equal(t, 1, strings.Count(body, "DR-1"))
		assert.NotContains(t, body, "end-item")
		for line := range strings.SplitSeq(body, "\n") {
			if strings.Contains(line, "DR-1") {
				assert.LessOrEqual(t, ansi.StringWidth(line), 80)
				assert.Contains(t, line, "…")
			}
		}
	})
}

func TestOverviewSidebarStays(t *testing.T) {
	s := newTestOverviewScreen(120, 24, overviewFull(), false)
	s.move(1000)
	body := ansi.Strip(s.view(120, s.bodyHeight()))
	assert.Contains(t, body, " M11")
	assert.Contains(t, body, " Markdown with goldmark")
	assert.Contains(t, body, " 0 Overview")
	assert.Contains(t, body, " 1 ✓ ingest")
	for _, line := range s.sidebarLines("overview") {
		if strings.Contains(line, "0 Overview") {
			assert.Contains(t, line, "\x1b[7m")
		}
	}
}

func TestOverviewScrollBarMoves(t *testing.T) {
	s := newTestOverviewScreen(80, 24, overviewFull(), false)
	first := strings.Split(s.view(80, s.bodyHeight()), "\n")
	assert.True(t, strings.HasSuffix(first[0], "┃"), "bar starts at the top")

	s.move(1000)
	last := strings.Split(s.view(80, s.bodyHeight()), "\n")
	assert.False(t, strings.Contains(last[0], "┃"), "bar leaves the top")
	assert.True(t, strings.HasSuffix(last[len(last)-1], "┃"), "bar reaches the bottom")
}

func TestOverviewUnreadableTask(t *testing.T) {
	ov := app.Overview{
		ID:      "M9",
		Title:   "Headless PR phase",
		State:   "cannot read plan.md: bad frontmatter",
		Symbol:  pipeline.StateFailed,
		Broken:  "plan.md",
		Spec:    app.Spec{Path: "/project/pear-asdlc/specs/M9.md", Name: "specs/M9.md"},
		Changes: app.Changes{},
	}
	s := newTestOverviewScreen(80, 24, ov, false)
	body := ansi.Strip(s.view(80, s.bodyHeight()))
	assert.Contains(t, body, "›✗ cannot read plan.md: bad frontmatter")
	assert.Contains(t, body, " Spec  specs/M9.md")
	assert.NotContains(t, body, "Phases")
	assert.NotContains(t, body, "Changes  ")

	cmd := s.handleKey(keyText('o'))
	require.NotNil(t, cmd)
	assert.Equal(t, "broken", s.currentRow().open)
	assert.Equal(t, "/project/pear-asdlc/.agents/work/M9/plan.md", s.brokenPath())

	root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
	content := ansi.Strip(root.View().Content)
	assert.Contains(t, content, " 0 Overview")
	assert.NotContains(t, content, "c Commits")
	assert.NotContains(t, content, "d Full diff")
	assert.NotContains(t, content, "✓  ingest")
}

func noticeText(t *testing.T, cmd tea.Cmd) string {
	t.Helper()
	require.NotNil(t, cmd)
	msg := cmd()
	note, ok := msg.(noticeMsg)
	require.True(t, ok, "message is %T", msg)
	return note.text
}

func selectOverviewRow(t *testing.T, s *overviewScreen, id string) {
	t.Helper()
	for i, row := range s.rows() {
		if row.id == id {
			s.cursorPos = i
			s.cursorID = id
			return
		}
	}
	t.Fatalf("row %q not found", id)
}

func TestOverviewKeys(t *testing.T) {
	t.Run("cursor reaches each row at 60 by 16", func(t *testing.T) {
		s := newTestOverviewScreen(60, 16, overviewFull(), false)
		seen := map[string]bool{}
		for {
			id := s.currentRow().id
			require.False(t, seen[id], "row %s selected twice", id)
			seen[id] = true
			body := ansi.Strip(s.view(60, s.bodyHeight()))
			assert.Equal(t, 1, strings.Count(body, "›"), "row %s", id)
			if s.cursorPos == len(s.rows())-1 {
				break
			}
			s.handleKey(keyCode(tea.KeyDown))
		}
		assert.Equal(t, len(s.rows()), len(seen))
		first := s.currentRow().id
		s.handleKey(keyCode(tea.KeyDown))
		assert.Equal(t, first, s.currentRow().id)
	})

	t.Run("enter and o on each kind of row", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		s := newTestOverviewScreen(80, 24, overviewFull(), false)
		noEnter := []string{"detail", "notice", "choices", "decide",
			"changes", "commits", "size", "problem", "notcompared"}
		for _, id := range noEnter {
			selectOverviewRow(t, s, id)
			assert.Equal(t, "There is nothing to open here yet.", noticeText(t, s.handleKey(keyCode(tea.KeyEnter))), id)
		}
		for _, id := range []string{"state", "item:DR-1", "more", "phase:ingest"} {
			selectOverviewRow(t, s, id)
			cmd := s.handleKey(keyCode(tea.KeyEnter))
			require.NotNil(t, cmd, id)
			_, ok := cmd().(openPhaseMsg)
			assert.True(t, ok, id)
		}
		noFile := append([]string{"link", "state", "item:DR-1", "more", "phase:ingest"}, noEnter...)
		for _, id := range noFile {
			selectOverviewRow(t, s, id)
			assert.Equal(t, "There is no file to open here.", noticeText(t, s.handleKey(keyText('o'))), id)
		}
		selectOverviewRow(t, s, "link")
		msg := s.handleKey(keyCode(tea.KeyEnter))()
		note, ok := msg.(noticeMsg)
		require.True(t, ok)
		assert.Equal(t, "No browser program found. Copy the link.", note.text)

		selectOverviewRow(t, s, "spec")
		assert.NotNil(t, s.handleKey(keyText('o')))
		cmd := s.handleKey(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		opened, ok := cmd().(openSpecMsg)
		require.True(t, ok)
		assert.Equal(t, "M11", opened.id)
		assert.Equal(t, "This key works only in the task list.", noticeText(t, s.handleKey(keyText('q'))))
		assert.Equal(t, "This key works only in the task list.", noticeText(t, s.handleKey(keyText('/'))))
	})

	t.Run("link that is not a web address", func(t *testing.T) {
		ov := overviewPR()
		ov.Link = "file:///x"
		s := newTestOverviewScreen(80, 24, ov, false)
		selectOverviewRow(t, s, "link")
		msg := s.handleKey(keyCode(tea.KeyEnter))()
		note, ok := msg.(noticeMsg)
		require.True(t, ok)
		assert.Equal(t, "The link is not a web address.", note.text)
	})
}

func TestOverviewReads(t *testing.T) {
	t.Run("one read at a time", func(t *testing.T) {
		s := newOverviewScreen(context.Background(), "/project/pear-asdlc", "M9", newStyles(false))
		s.update(tea.WindowSizeMsg{Width: 80, Height: 24})
		calls := 0
		s.read = func(context.Context) (app.Overview, error) {
			calls++
			return overviewPR(), nil
		}
		cmd1 := s.update(tasksMsg{tasks: sampleTasks(testNow), now: testNow})
		require.NotNil(t, cmd1)
		assert.Nil(t, s.update(tasksMsg{tasks: sampleTasks(testNow), now: testNow}))
		msg := cmd1()
		overview, ok := msg.(overviewMsg)
		require.True(t, ok)
		s.update(overview)
		assert.Equal(t, 1, calls)
		cmd2 := s.update(tasksMsg{tasks: sampleTasks(testNow), now: testNow})
		require.NotNil(t, cmd2)
	})

	t.Run("late result of a closed screen changes nothing", func(t *testing.T) {
		old := newTestOverviewScreen(80, 24, overviewPR(), false)
		closed := overviewMsg{owner: old, ov: overviewPlan(), err: nil}
		fresh := newTestOverviewScreen(80, 24, overviewPR(), false)
		fresh.update(closed)
		assert.Equal(t, "M9", fresh.ov.ID)
	})

	t.Run("error keeps the data", func(t *testing.T) {
		s := newTestOverviewScreen(80, 24, overviewPlan(), false)
		s.update(overviewMsg{owner: s, err: errors.New("read failed")})
		assert.Equal(t, "M11", s.ov.ID)
		body := ansi.Strip(s.view(80, s.bodyHeight()))
		assert.Contains(t, body, "✗ read failed")
		assert.Contains(t, body, "plan needs your review, 7 decisions")
	})

	t.Run("cursor stays on its row", func(t *testing.T) {
		s := newTestOverviewScreen(80, 24, overviewPR(), false)
		selectOverviewRow(t, s, "phase:verify")
		s.update(overviewMsg{owner: s, ov: overviewPR()})
		assert.Equal(t, "phase:verify", s.cursorID)

		next := overviewPR()
		next.Detail = ""
		s.cursorPos = 0
		s.cursorID = "detail"
		s.update(overviewMsg{owner: s, ov: next})
		assert.Equal(t, 0, s.cursorPos)
		assert.Equal(t, "state", s.cursorID)
	})
}

func TestOverviewWithoutColor(t *testing.T) {
	ov := overviewPR()
	ov.Phases = []app.PhaseResult{
		overviewPhase(artifact.PhaseIngest, 1, pipeline.StateDone, "done"),
		overviewPhase(artifact.PhaseResearch, 1, pipeline.StateFailed, "failed"),
		overviewPhase(artifact.PhasePlan, 1, pipeline.StateOutOfDate, "out of date: reason"),
		overviewPhase(artifact.PhaseImplement, 1, pipeline.StateNotStarted, "not started"),
		overviewPhase(artifact.PhaseVerify, 1, pipeline.StateSkipped, "skipped"),
		overviewPhase(artifact.PhasePR, 1, pipeline.StateNeedsReview, "needs review"),
	}
	m := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))

	out := m.View().Content
	plain := ansi.Strip(out)

	assert.NotRegexp(t, colorCode, out)
	assert.Contains(t, out, "\x1b[7m")
	for _, symbol := range []string{"✓", "◆", "✗", "↻", "○", "–"} {
		assert.Contains(t, plain, symbol)
	}
}

func TestNextTask(t *testing.T) {
	cases := []struct {
		name     string
		tasks    []app.TaskSummary
		current  string
		inList   bool
		wantID   string
		wantNote string
	}{
		{
			name: "list cursor task needs you",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupNeedsYou),
				simpleTask("B", "B", app.GroupNeedsYou),
			},
			current: "B", inList: true, wantID: "B",
		},
		{
			name: "list cursor task ready",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupReady),
				simpleTask("B", "B", app.GroupNeedsYou),
			},
			current: "A", inList: true, wantID: "B",
		},
		{
			name: "list no task needs you",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupReady),
			},
			current: "A", inList: true, wantNote: "No task needs you.",
		},
		{
			name: "overview next in list order",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupNeedsYou),
				simpleTask("B", "B", app.GroupReady),
				simpleTask("C", "C", app.GroupNeedsYou),
				simpleTask("D", "D", app.GroupNeedsYou),
			},
			current: "B", wantID: "C",
		},
		{
			name: "overview follows the current task",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupNeedsYou),
				simpleTask("C", "C", app.GroupNeedsYou),
				simpleTask("D", "D", app.GroupNeedsYou),
			},
			current: "C", wantID: "D",
		},
		{
			name: "overview wraps to the first task",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupNeedsYou),
				simpleTask("C", "C", app.GroupNeedsYou),
				simpleTask("D", "D", app.GroupNeedsYou),
			},
			current: "D", wantID: "A",
		},
		{
			name: "overview only task that needs you",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupNeedsYou),
				simpleTask("B", "B", app.GroupReady),
			},
			current: "A", wantNote: "No other task needs you.",
		},
		{
			name: "overview no task needs you",
			tasks: []app.TaskSummary{
				simpleTask("A", "A", app.GroupReady),
			},
			current: "A", wantNote: "No task needs you.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task, note := nextTask(tc.tasks, tc.current, tc.inList)
			assert.Equal(t, tc.wantID, task.ID)
			assert.Equal(t, tc.wantNote, note)
		})
	}
}

func TestOverviewNoSpecFile(t *testing.T) {
	ov := overviewPR()
	ov.Spec = app.Spec{Problem: "read /project/pear-asdlc/.agents/work/M9/spec.md: no such file or directory"}
	s := newTestOverviewScreen(80, 24, ov, false)
	selectOverviewRow(t, s, "spec")

	assert.Equal(t, ov.Spec.Problem, noticeText(t, s.handleKey(keyCode(tea.KeyEnter))))
	assert.Equal(t, ov.Spec.Problem, noticeText(t, s.handleKey(keyText('o'))))
}
