package tui

import (
	"context"
	"os"
	"os/exec"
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
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

const runTaskID = "task-one"

// projectTask is a task of a real project, open in the overview.
type projectTask struct {
	t        *testing.T
	root     string
	dir      string
	model    *rootModel
	overview *overviewScreen
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.Command("git", args...).CombinedOutput()
	require.NoError(t, err, string(out))
}

// newProjectTask makes a repository with a task whose plan waits for review.
func newProjectTask(t *testing.T) *projectTask {
	t.Helper()
	root := t.TempDir()
	gitRun(t, root, "init", "-q", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".agents/work/\n"), 0o644))
	gitRun(t, root, "add", ".gitignore")
	gitRun(t, root, "commit", "-q", "-m", "first")
	p := &projectTask{t: t, root: root, dir: filepath.Join(root, ".agents", "work", runTaskID)}
	require.NoError(t, os.MkdirAll(p.dir, 0o755))
	p.write("spec.md", "spec\n")
	p.write("ingest.md", "---\ntask_id: task-one\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nopen_questions: 0\nblocking_questions: 0\nassumptions: 0\n---\n\n## Summary\n\nIngest summary.\n")
	p.write("research.md", "---\ntask_id: task-one\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n\n## Summary\n\nResearch summary.\n")
	p.write("plan.md", projectPlan(1, "Proposal one."))
	return p
}

func projectPlan(version int, proposal string) string {
	return "---\ntask_id: task-one\nphase: plan\nversion: " + string(rune('0'+version)) +
		"\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: pending\n" +
		"decisions_for_review: 1\nphases: 0\nsteps: 0\n---\n\n## Summary\n\nPlan summary.\n\n" +
		"## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n|----|----------|----------|--------|\n" +
		"| DR-1 | Which way? | " + proposal + " | Because. |\n"
}

func (p *projectTask) write(name, content string) {
	p.t.Helper()
	require.NoError(p.t, os.WriteFile(filepath.Join(p.dir, name), []byte(content), 0o644))
}

// open opens the overview of the task and reads it.
func (p *projectTask) open() {
	p.t.Helper()
	p.model = newRoot(context.Background(), p.root, app.NewTaskList(p.root), newStyles(false))
	p.model.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	p.overview = newOverviewScreen(context.Background(), p.root, runTaskID, p.model.styles)
	p.overview.update(tea.WindowSizeMsg{Width: 120, Height: 34})
	p.model.screens = append(p.model.screens, p.overview)
	p.read()
}

// read reads the task from disk, as the tick does.
func (p *projectTask) read() {
	p.t.Helper()
	cmd := p.overview.startRead()
	require.NotNil(p.t, cmd)
	msg, ok := cmd().(overviewMsg)
	require.True(p.t, ok)
	require.NoError(p.t, msg.err)
	p.model.Update(msg)
}

// run takes the lock of the task and records a running phase.
func (p *projectTask) run(phase artifact.Phase) *runstate.Lock {
	p.t.Helper()
	lock, err := runstate.Acquire(context.Background(), p.dir)
	require.NoError(p.t, err)
	p.t.Cleanup(func() { _ = lock.Release() })
	require.NoError(p.t, runstate.Write(p.dir, runstate.State{Phase: string(phase), StartedAt: time.Now().UTC()}))
	return lock
}

func (p *projectTask) press(r rune) tea.Cmd {
	_, cmd := p.model.Update(keyText(r))
	return cmd
}

// phase opens a phase with its digit and returns its screen and text.
func (p *projectTask) phase(digit rune) (*phaseScreen, string) {
	p.t.Helper()
	cmd := p.press(digit)
	require.NotNil(p.t, cmd)
	p.model.Update(cmd())
	s, ok := p.model.topScreen().(*phaseScreen)
	require.True(p.t, ok, p.model.notice)
	return s, p.screen()
}

// notice presses a digit and returns the notice of the last row.
func (p *projectTask) notice(digit rune) string {
	p.t.Helper()
	cmd := p.press(digit)
	require.NotNil(p.t, cmd)
	msg := cmd()
	_, next := p.model.Update(msg)
	if next != nil {
		p.model.Update(next())
	}
	return p.model.notice
}

func (p *projectTask) screen() string {
	return ansi.Strip(p.model.View().Content)
}

func TestPhaseWhileTheTaskRuns(t *testing.T) {
	t.Run("the running phase has no gate", func(t *testing.T) {
		p := newProjectTask(t)
		p.open()
		_, text := p.phase('3')
		require.Contains(t, text, "plan needs your review")
		require.Contains(t, text, "approve")

		lock := p.run(artifact.PhasePlan)
		p.read()
		text = p.screen()
		assert.Contains(t, text, "● plan running")
		assert.Contains(t, text, "Which way?")
		assert.NotContains(t, text, "needs your review")
		assert.NotContains(t, text, "approve")
		assert.NotContains(t, text, "You decide")

		require.NoError(t, lock.Release())
		require.NoError(t, runstate.Write(p.dir, runstate.State{
			Phase: "plan", StartedAt: time.Now().UTC(), EndedAt: time.Now().UTC(), Result: runstate.ResultEnded,
		}))
		p.read()
		assert.Contains(t, p.screen(), "plan needs your review")
	})

	t.Run("a half-written file keeps the last version, then shows the new one", func(t *testing.T) {
		p := newProjectTask(t)
		p.open()
		s, _ := p.phase('3')
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
		p.model.Update(keyCode(tea.KeyEnter))
		lock := p.run(artifact.PhasePlan)
		p.read()

		p.write("plan.md", "---\ntask_id: task-one\n")
		p.read()
		text := p.screen()
		assert.Contains(t, text, "Proposal one.")
		assert.NotContains(t, text, "cannot read")

		p.write("plan.md", projectPlan(2, "Proposal two."))
		p.read()
		text = p.screen()
		assert.Contains(t, text, "Proposal two.")
		assert.Contains(t, text, "changed in v2")
		require.NoError(t, lock.Release())
	})

	t.Run("a phase that runs without an artifact says so", func(t *testing.T) {
		p := newProjectTask(t)
		p.open()
		assert.Equal(t, "implement has not started yet.", p.notice('4'))
		lock := p.run(artifact.PhaseImplement)
		p.read()
		assert.Equal(t, "implement is running and has no artifact yet.", p.notice('4'))
		_, text := p.phase('1')
		assert.Contains(t, text, "Ingest summary.")
		require.NoError(t, lock.Release())
	})

	t.Run("opened while a file is half-written", func(t *testing.T) {
		p := newProjectTask(t)
		p.write("plan.md", "---\ntask_id: task-one\n")
		lock := p.run(artifact.PhasePlan)
		p.open()
		assert.Equal(t, "pear cannot read plan.md yet, because the task runs.", p.notice('3'))
		_, text := p.phase('2')
		assert.Contains(t, text, "Research summary.")
		assert.NotContains(t, text, "cannot read")

		require.NoError(t, lock.Release())
		p.read()
		_, text = p.phase('3')
		assert.Contains(t, text, "cannot read plan.md")
		assert.Contains(t, text, "task_id: task-one")
	})

	t.Run("a failed session shows its reason", func(t *testing.T) {
		p := newProjectTask(t)
		require.NoError(t, runstate.Write(p.dir, runstate.State{
			Phase: "plan", StartedAt: time.Now().UTC(), EndedAt: time.Now().Add(time.Second).UTC(),
			Result: runstate.ResultFailed, Reason: "pi did not change plan.md",
		}))
		p.open()
		_, text := p.phase('3')
		assert.Contains(t, text, "✗ plan failed: pi did not change plan.md")
		assert.Contains(t, text, "approve")
		_, text = p.phase('1')
		assert.Contains(t, text, "✓ ingest done")
	})
}

func TestPhasesOfATaskWithItsOwnWorktree(t *testing.T) {
	p := newProjectTask(t)
	folder, err := worktree.Ensure(context.Background(), worktree.Options{Root: p.root, Dir: p.dir, TaskID: runTaskID})
	require.NoError(t, err)
	require.NotEqual(t, p.root, folder)
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	// The agent works in the worktree and writes through its link.
	linked := filepath.Join(folder, ".agents", "work", runTaskID)
	require.NoError(t, os.WriteFile(filepath.Join(linked, "plan.md"), []byte(projectPlan(1, "From the worktree.")), 0o644))
	p.open()
	require.Equal(t, folder, p.overview.ov.Worktree.Path)

	for digit, want := range map[rune]string{'1': "Ingest summary.", '2': "Research summary.", '3': "Plan summary."} {
		_, text := p.phase(digit)
		assert.Contains(t, text, want)
	}
	s, _ := p.phase('3')
	assert.Equal(t, filepath.Join(p.dir, "plan.md"), s.page.Path, "o opens the file in the checkout")
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
	p.model.Update(keyCode(tea.KeyEnter))
	require.Contains(t, p.screen(), "From the worktree.")

	require.NoError(t, os.WriteFile(filepath.Join(linked, "plan.md"), []byte(projectPlan(2, "Changed there.")), 0o644))
	p.read()
	assert.Contains(t, p.screen(), "Changed there.")
	assert.Contains(t, p.screen(), "changed in v2")
}

func TestPhaseDoesNotStopTheWorktreeSizeCount(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), make([]byte, 4096), 0o644))
	page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan", pipeline.StateDone)
	root := newTestPhaseRoot(t, overviewForPages("Markdown with goldmark", page), newStyles(false))
	overview := root.screens[len(root.screens)-2].(*overviewScreen)
	ov := overview.ov
	ov.Worktree = app.Worktree{Path: dir, Name: dir}
	count := overview.update(overviewMsg{owner: overview, ov: ov})
	require.NotNil(t, count)

	root.Update(count())

	assert.True(t, overview.worktreeHasSize, "the count arrives below the phase")
	assert.False(t, overview.worktreeCounting)
	assert.True(t, strings.Contains(ansi.Strip(overview.view(120, 30)), "up to"))
}

func TestSidebarsKeepTheColorOfTheSymbols(t *testing.T) {
	ov := overviewPlan()
	s := newTestOverviewScreen(120, 34, ov, true)
	st := s.styles
	state := displayState(ov.Gate, artifact.PhasePlan, ov.Phases[2].State)
	symbol, style := st.symbolFor(state)
	for _, selected := range []string{overviewSelected, "plan"} {
		colored := st.selected(style, selected == "plan").Render(symbol)
		assert.Contains(t, s.phaseLine(selected), colored, "one line, %s selected", selected)
		assert.Contains(t, strings.Join(s.sidebarLines(selected), "\n"), colored, "sidebar, %s selected", selected)
	}
}

func TestPhaseThatFailedWithoutAnArtifactSaysSo(t *testing.T) {
	p := newProjectTask(t)
	require.NoError(t, runstate.Write(p.dir, runstate.State{
		Phase: "implement", StartedAt: time.Now().UTC(), EndedAt: time.Now().Add(time.Second).UTC(),
		Result: runstate.ResultFailed, Reason: "boom",
	}))
	p.open()
	assert.Equal(t, "implement failed and has no artifact.", p.notice('4'))
}
