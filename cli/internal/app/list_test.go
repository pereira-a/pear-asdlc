package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func listIngest(id, title string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ntask_title: %q\n---\n", id, title)
}

func listIngestBlock(id string, questions int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\nstatus: complete\ngate: block\nblocking_questions: %d\ntask_title: %q\n---\n", id, questions, "Blocked task")
}

func listResearch(id, gate string, questions, contradicted int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: %s\nblocking_questions: %d\ncontradicted_assumptions: %d\n---\n", id, gate, questions, contradicted)
}

func listPlan(id, review string, decisions int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: %s\ndecisions_for_review: %d\n---\n\n## Summary\n\nx\n", id, review, decisions)
}

func listImplement(id, status, gate, branch string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: %s\ngate: %s\nbranch: %s\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n", id, status, gate, branch)
}

func listVerifySkipped(id string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: SKIPPED\nskipped_by: user\n---\n", id)
}

func listVerifyGo(id, commit string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nverified_commit: %s\n---\n", id, commit)
}

func listVerifyNoGo(id string, noGoCount int, returnsTo string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: NO_GO\nreturns_to: %s\nblockers: 1\nno_go_count: %d\n---\n\n## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|---------|----------|------------|\n| V-1 | blocker | fix it | log | %s |\n", id, returnsTo, noGoCount, returnsTo)
}

func listPRComplete(id string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: complete\npr_url: https://example.com/pull/1\n---\n", id)
}

func listPRFailed(id string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: failed\n---\n", id)
}

func listPRPrepared(id, headCommit, base, head string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: prepared\nreview: pending\napproval:\nhead_commit: %s\nbase: %s\nhead: %s\nstate: draft\nlabels: []\nreviewers: []\npr_url:\npr_number:\nfailure:\n---\n\n# PR: Title\n\n## Title\n\n`feat: test`\n\n## Description\n\nThe description.\n", id, headCommit, base, head)
}

func listWrite(t *testing.T, root, id string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(root, ".agents", "work", id)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	return dir
}

func listRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init", "-b", "main")
	return root
}

func listCommitBranch(t *testing.T, root, branch string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(root, "file.txt"), []byte("one\n"), 0o644))
	runGit(t, root, "add", "file.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "one")
	tip := runGit(t, root, "rev-parse", "HEAD")
	runGit(t, root, "branch", branch)
	return tip
}

func listRead(t *testing.T, root string) []app.TaskSummary {
	t.Helper()
	got, err := app.NewTaskList(root).Read(context.Background())
	require.NoError(t, err)
	return got
}

func listOnly(t *testing.T, got []app.TaskSummary, id string) app.TaskSummary {
	t.Helper()
	for _, s := range got {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("task %s not in result", id)
	return app.TaskSummary{}
}

func TestTaskListReadsTasks(t *testing.T) {
	root := listRepo(t)
	listWrite(t, root, "task-a", map[string]string{
		"ingest.md": listIngest("task-a", "Alpha task"),
	})
	listWrite(t, root, "task-b", map[string]string{
		"ingest.md":   listIngest("task-b", "Beta task"),
		"research.md": listResearch("task-b", "pass", 0, 0),
		"plan.md":     listPlan("task-b", "pending", 2),
	})
	listWrite(t, root, "task-c", map[string]string{
		"ingest.md": listIngest("task-c", ""),
	})
	empty := filepath.Join(root, ".agents", "work", "empty")
	require.NoError(t, os.MkdirAll(filepath.Join(empty, "logs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(empty, "logs", "x.jsonl"), []byte("{}\n"), 0o644))

	got := listRead(t, root)

	require.Len(t, got, 3)
	a := listOnly(t, got, "task-a")
	assert.Equal(t, "Alpha task", a.Title)
	assert.Equal(t, app.GroupReady, a.Group)
	assert.Equal(t, artifact.PhaseResearch, a.Phase)
	assert.Equal(t, "research is next", a.Need)
	b := listOnly(t, got, "task-b")
	assert.Equal(t, "Beta task", b.Title)
	assert.Equal(t, app.GroupNeedsYou, b.Group)
	assert.Equal(t, artifact.PhasePlan, b.Phase)
	assert.Equal(t, "plan review, 2 decisions", b.Need)
	assert.Equal(t, pipeline.GatePlanReview, b.Gate)
	c := listOnly(t, got, "task-c")
	assert.Equal(t, "", c.Title)
	assert.Equal(t, app.GroupReady, c.Group)
}

func TestTaskListGroups(t *testing.T) {
	assertGroup := func(t *testing.T, s app.TaskSummary, group app.TaskGroup, phase artifact.Phase, need string) {
		t.Helper()
		assert.Equal(t, group, s.Group)
		assert.Equal(t, phase, s.Phase)
		assert.Equal(t, need, s.Need)
	}

	t.Run("load error", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "broken-plan", map[string]string{
			"ingest.md": listIngest("broken-plan", "Broken task"),
			"plan.md":   "no frontmatter\n",
		})
		s := listOnly(t, listRead(t, root), "broken-plan")
		assertGroup(t, s, app.GroupFailed, artifact.PhasePlan, "cannot read plan.md")
		assert.Nil(t, s.Phases)
		assert.Equal(t, "Broken task", s.Title)
	})

	t.Run("run action", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "run-task", map[string]string{
			"ingest.md": listIngest("run-task", "Run task"),
		})
		s := listOnly(t, listRead(t, root), "run-task")
		assertGroup(t, s, app.GroupReady, artifact.PhaseResearch, "research is next")
		assert.Equal(t, pipeline.GateKind(""), s.Gate)
	})

	t.Run("first no go returns to implement", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "retry-task", map[string]string{
			"ingest.md":    listIngest("retry-task", "Retry"),
			"research.md":  listResearch("retry-task", "pass", 0, 0),
			"plan.md":      listPlan("retry-task", "approved", 0),
			"implement.md": listImplement("retry-task", "complete", "pass", "feat/retry"),
			"verify.md":    listVerifyNoGo("retry-task", 1, "implement"),
		})
		s := listOnly(t, listRead(t, root), "retry-task")
		assertGroup(t, s, app.GroupReady, artifact.PhaseImplement, "implement is next")
	})

	t.Run("open action", func(t *testing.T) {
		root := listRepo(t)
		tip := listCommitBranch(t, root, "feat/open")
		dir := listWrite(t, root, "open-task", map[string]string{
			"ingest.md":    listIngest("open-task", "Open"),
			"research.md":  listResearch("open-task", "pass", 0, 0),
			"plan.md":      listPlan("open-task", "approved", 0),
			"implement.md": listImplement("open-task", "complete", "pass", "feat/open"),
			"verify.md":    listVerifyGo("open-task", tip[:7]),
			"pr.md":        listPRPrepared("open-task", tip, "main", "feat/open"),
		})
		approvePRFile(t, dir)
		s := listOnly(t, listRead(t, root), "open-task")
		assertGroup(t, s, app.GroupReady, artifact.PhasePR, "pull request is next")
	})

	t.Run("done action", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "done-task", map[string]string{
			"ingest.md":    listIngest("done-task", "Done"),
			"research.md":  listResearch("done-task", "pass", 0, 0),
			"plan.md":      listPlan("done-task", "approved", 0),
			"implement.md": listImplement("done-task", "complete", "pass", "feat/done"),
			"verify.md":    listVerifyGo("done-task", "1234567"),
			"pr.md":        listPRComplete("done-task"),
		})
		s := listOnly(t, listRead(t, root), "done-task")
		assertGroup(t, s, app.GroupDone, artifact.PhasePR, "pull request open")
	})

	t.Run("ingest questions", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "questions-task", map[string]string{
			"ingest.md": listIngestBlock("questions-task", 2),
		})
		s := listOnly(t, listRead(t, root), "questions-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseIngest, "ingest, 2 questions")
		assert.Equal(t, pipeline.GateQuestions, s.Gate)
	})

	t.Run("ingest one question", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "one-task", map[string]string{
			"ingest.md": listIngestBlock("one-task", 1),
		})
		s := listOnly(t, listRead(t, root), "one-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseIngest, "ingest, 1 question")
	})

	t.Run("research questions and assumption", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "research-task", map[string]string{
			"ingest.md":   listIngest("research-task", "Research"),
			"research.md": listResearch("research-task", "block", 1, 1),
		})
		s := listOnly(t, listRead(t, root), "research-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseResearch, "research, 1 question, 1 contradicted assumption")
	})

	t.Run("research without assumptions", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "research-zero", map[string]string{
			"ingest.md":   listIngest("research-zero", "Research"),
			"research.md": listResearch("research-zero", "block", 2, 0),
		})
		s := listOnly(t, listRead(t, root), "research-zero")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseResearch, "research, 2 questions")
	})

	t.Run("plan review", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "plan-task", map[string]string{
			"ingest.md":   listIngest("plan-task", "Plan"),
			"research.md": listResearch("plan-task", "pass", 0, 0),
			"plan.md":     listPlan("plan-task", "pending", 7),
		})
		s := listOnly(t, listRead(t, root), "plan-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePlan, "plan review, 7 decisions")
	})

	t.Run("plan review with zero decisions", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "plan-zero", map[string]string{
			"ingest.md":   listIngest("plan-zero", "Plan"),
			"research.md": listResearch("plan-zero", "pass", 0, 0),
			"plan.md":     listPlan("plan-zero", "pending", 0),
		})
		s := listOnly(t, listRead(t, root), "plan-zero")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePlan, "plan review, 0 decisions")
	})

	t.Run("implement failed", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "implement-task", map[string]string{
			"ingest.md":    listIngest("implement-task", "Implement"),
			"research.md":  listResearch("implement-task", "pass", 0, 0),
			"plan.md":      listPlan("implement-task", "approved", 0),
			"implement.md": listImplement("implement-task", "failed", "fail", "feat/implement"),
		})
		s := listOnly(t, listRead(t, root), "implement-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseImplement, "implement failed")
	})

	t.Run("no go back to plan", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "nogo-task", map[string]string{
			"ingest.md":    listIngest("nogo-task", "NoGo"),
			"research.md":  listResearch("nogo-task", "pass", 0, 0),
			"plan.md":      listPlan("nogo-task", "approved", 0),
			"implement.md": listImplement("nogo-task", "complete", "pass", "feat/nogo"),
			"verify.md":    listVerifyNoGo("nogo-task", 1, "plan"),
		})
		s := listOnly(t, listRead(t, root), "nogo-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePlan, "NO_GO, back to plan")
	})

	t.Run("repeated no go", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "repeat-task", map[string]string{
			"ingest.md":    listIngest("repeat-task", "Repeat"),
			"research.md":  listResearch("repeat-task", "pass", 0, 0),
			"plan.md":      listPlan("repeat-task", "approved", 0),
			"implement.md": listImplement("repeat-task", "complete", "pass", "feat/repeat"),
			"verify.md":    listVerifyNoGo("repeat-task", 2, "implement"),
		})
		s := listOnly(t, listRead(t, root), "repeat-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseVerify, "repeated NO_GO")
	})

	t.Run("branch missing", func(t *testing.T) {
		root := listRepo(t)
		listWrite(t, root, "branch-task", map[string]string{
			"ingest.md":    listIngest("branch-task", "Branch"),
			"research.md":  listResearch("branch-task", "pass", 0, 0),
			"plan.md":      listPlan("branch-task", "approved", 0),
			"implement.md": listImplement("branch-task", "complete", "pass", "feat/missing"),
			"verify.md":    listVerifyGo("branch-task", "1234567"),
		})
		s := listOnly(t, listRead(t, root), "branch-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhaseVerify, "branch missing")
	})

	t.Run("final review", func(t *testing.T) {
		root := listRepo(t)
		tip := listCommitBranch(t, root, "feat/final")
		listWrite(t, root, "final-task", map[string]string{
			"ingest.md":    listIngest("final-task", "Final"),
			"research.md":  listResearch("final-task", "pass", 0, 0),
			"plan.md":      listPlan("final-task", "approved", 0),
			"implement.md": listImplement("final-task", "complete", "pass", "feat/final"),
			"verify.md":    listVerifyGo("final-task", tip[:7]),
		})
		s := listOnly(t, listRead(t, root), "final-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePR, "your review")
	})

	t.Run("pr failed", func(t *testing.T) {
		root := listRepo(t)
		tip := listCommitBranch(t, root, "feat/prfail")
		listWrite(t, root, "prfail-task", map[string]string{
			"ingest.md":    listIngest("prfail-task", "PR fail"),
			"research.md":  listResearch("prfail-task", "pass", 0, 0),
			"plan.md":      listPlan("prfail-task", "approved", 0),
			"implement.md": listImplement("prfail-task", "complete", "pass", "feat/prfail"),
			"verify.md":    listVerifyGo("prfail-task", tip[:7]),
			"pr.md":        listPRFailed("prfail-task"),
		})
		s := listOnly(t, listRead(t, root), "prfail-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePR, "pull request failed")
	})

	t.Run("pr review", func(t *testing.T) {
		root := listRepo(t)
		tip := listCommitBranch(t, root, "feat/prreview")
		listWrite(t, root, "prreview-task", map[string]string{
			"ingest.md":    listIngest("prreview-task", "PR review"),
			"research.md":  listResearch("prreview-task", "pass", 0, 0),
			"plan.md":      listPlan("prreview-task", "approved", 0),
			"implement.md": listImplement("prreview-task", "complete", "pass", "feat/prreview"),
			"verify.md":    listVerifyGo("prreview-task", tip[:7]),
			"pr.md":        listPRPrepared("prreview-task", tip, "main", "feat/prreview"),
		})
		s := listOnly(t, listRead(t, root), "prreview-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePR, "approve pull request")
	})

	t.Run("open failed", func(t *testing.T) {
		root := listRepo(t)
		tip := listCommitBranch(t, root, "feat/openfail")
		dir := listWrite(t, root, "openfail-task", map[string]string{
			"ingest.md":    listIngest("openfail-task", "Open fail"),
			"research.md":  listResearch("openfail-task", "pass", 0, 0),
			"plan.md":      listPlan("openfail-task", "approved", 0),
			"implement.md": listImplement("openfail-task", "complete", "pass", "feat/openfail"),
			"verify.md":    listVerifyGo("openfail-task", tip[:7]),
			"pr.md":        listPRPrepared("openfail-task", tip, "main", "feat/openfail"),
		})
		approvePRFile(t, dir)
		path := filepath.Join(dir, "pr.md")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		updated := strings.Replace(string(data), "status: prepared", "status: failed", 1)
		require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))
		s := listOnly(t, listRead(t, root), "openfail-task")
		assertGroup(t, s, app.GroupNeedsYou, artifact.PhasePR, "pull request not opened")
	})
}

func TestTaskListKeepsOtherTasks(t *testing.T) {
	root := listRepo(t)
	listWrite(t, root, "broken-plan", map[string]string{
		"ingest.md": listIngest("broken-plan", "Broken"),
		"plan.md":   "---\ntask_id: broken-plan\n",
	})
	listWrite(t, root, "good-task", map[string]string{
		"ingest.md": listIngest("good-task", "Good"),
	})

	got := listRead(t, root)

	require.Len(t, got, 2)
	broken := listOnly(t, got, "broken-plan")
	assert.Equal(t, app.GroupFailed, broken.Group)
	assert.Equal(t, "cannot read plan.md", broken.Need)
	assert.Equal(t, artifact.PhasePlan, broken.Phase)
	good := listOnly(t, got, "good-task")
	assert.Equal(t, app.GroupReady, good.Group)
}

func TestTaskListOrder(t *testing.T) {
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("newest artifact first", func(t *testing.T) {
		root := listRepo(t)
		dirs := map[string]string{}
		for _, entry := range []struct {
			id   string
			when time.Time
		}{
			{id: "task-a", when: base.Add(1 * time.Minute)},
			{id: "task-b", when: base.Add(3 * time.Minute)},
			{id: "task-c", when: base.Add(2 * time.Minute)},
		} {
			dir := listWrite(t, root, entry.id, map[string]string{
				"ingest.md": listIngest(entry.id, "Task"),
			})
			dirs[entry.id] = dir
			path := filepath.Join(dir, "ingest.md")
			require.NoError(t, os.Chtimes(path, entry.when, entry.when))
		}

		got := listRead(t, root)

		require.Len(t, got, 3)
		assert.Equal(t, []string{"task-b", "task-c", "task-a"}, listIDs(got))
	})

	t.Run("newer log changes nothing", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, "task-a", map[string]string{
			"ingest.md": listIngest("task-a", "Task"),
		})
		listWrite(t, root, "task-b", map[string]string{
			"ingest.md": listIngest("task-b", "Task"),
		})
		require.NoError(t, os.Chtimes(filepath.Join(dir, "ingest.md"), base, base))
		require.NoError(t, os.Chtimes(filepath.Join(root, ".agents", "work", "task-b", "ingest.md"), base.Add(time.Minute), base.Add(time.Minute)))
		lst := app.NewTaskList(root)
		_, err := lst.Read(context.Background())
		require.NoError(t, err)

		logDir := filepath.Join(dir, "logs")
		require.NoError(t, os.MkdirAll(logDir, 0o755))
		logPath := filepath.Join(logDir, "a.jsonl")
		require.NoError(t, os.WriteFile(logPath, []byte("{}\n"), 0o644))
		require.NoError(t, os.Chtimes(logPath, base.Add(time.Hour), base.Add(time.Hour)))

		got, err := lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []string{"task-b", "task-a"}, listIDs(got))
	})

	t.Run("equal times sort by ID", func(t *testing.T) {
		root := listRepo(t)
		for _, id := range []string{"task-z", "task-a", "task-m"} {
			dir := listWrite(t, root, id, map[string]string{
				"ingest.md": listIngest(id, "Task"),
			})
			require.NoError(t, os.Chtimes(filepath.Join(dir, "ingest.md"), base, base))
		}

		got := listRead(t, root)

		assert.Equal(t, []string{"task-a", "task-m", "task-z"}, listIDs(got))
	})

	t.Run("spec.md counts as the last change", func(t *testing.T) {
		root := listRepo(t)
		dirA := listWrite(t, root, "task-a", map[string]string{
			"ingest.md": listIngest("task-a", "Task"),
			"spec.md":   "spec\n",
		})
		dirB := listWrite(t, root, "task-b", map[string]string{
			"ingest.md": listIngest("task-b", "Task"),
			"spec.md":   "spec\n",
		})
		require.NoError(t, os.Chtimes(filepath.Join(dirA, "ingest.md"), base, base))
		require.NoError(t, os.Chtimes(filepath.Join(dirA, "spec.md"), base.Add(4*time.Minute), base.Add(4*time.Minute)))
		require.NoError(t, os.Chtimes(filepath.Join(dirB, "ingest.md"), base.Add(3*time.Minute), base.Add(3*time.Minute)))
		require.NoError(t, os.Chtimes(filepath.Join(dirB, "spec.md"), base.Add(3*time.Minute), base.Add(3*time.Minute)))

		got := listRead(t, root)

		assert.Equal(t, []string{"task-a", "task-b"}, listIDs(got))
	})
}

func listIDs(got []app.TaskSummary) []string {
	ids := make([]string, 0, len(got))
	for _, s := range got {
		ids = append(ids, s.ID)
	}
	return ids
}

func TestTaskListFollowsFiles(t *testing.T) {
	root := listRepo(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
	specPath := filepath.Join(root, "specs", "task-a.md")
	require.NoError(t, os.WriteFile(specPath, []byte("the spec\n"), 0o644))
	dirA := listWrite(t, root, "task-a", map[string]string{
		"spec.md":   "the spec\n",
		"ingest.md": strings.Replace(listIngest("task-a", "First"), "blocking_questions: 0", "source: file:specs/task-a.md\nblocking_questions: 0", 1),
	})
	listWrite(t, root, "task-old", map[string]string{
		"ingest.md": listIngest("task-old", "Old"),
	})
	lst := app.NewTaskList(root)

	got, err := lst.Read(context.Background())
	require.NoError(t, err)
	require.Len(t, got, 2)
	a := listOnly(t, got, "task-a")
	assert.Equal(t, "First", a.Title)
	assert.Equal(t, app.GroupReady, a.Group)
	assert.Equal(t, "research is next", a.Need)

	require.NoError(t, os.WriteFile(filepath.Join(dirA, "ingest.md"), []byte(
		strings.Replace(listIngest("task-a", "Changed"), "blocking_questions: 0", "source: file:specs/task-a.md\nblocking_questions: 0", 1)), 0o644))
	got, err = lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Changed", listOnly(t, got, "task-a").Title)

	later := time.Now().Add(time.Minute)
	require.NoError(t, os.WriteFile(specPath, []byte("the spec changed\n"), 0o644))
	require.NoError(t, os.Chtimes(specPath, later, later))
	got, err = lst.Read(context.Background())
	require.NoError(t, err)
	a = listOnly(t, got, "task-a")
	assert.Equal(t, artifact.PhaseIngest, a.Phase)
	assert.Equal(t, "ingest is next", a.Need)

	listWrite(t, root, "task-new", map[string]string{
		"ingest.md": listIngest("task-new", "New"),
	})
	got, err = lst.Read(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, 3)
	assert.Contains(t, listIDs(got), "task-new")

	require.NoError(t, os.RemoveAll(filepath.Join(root, ".agents", "work", "task-old")))
	got, err = lst.Read(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, 2)
	assert.NotContains(t, listIDs(got), "task-old")
}

func TestTaskListCallsGitOnlyAfterBranchChange(t *testing.T) {
	t.Run("with implement", func(t *testing.T) {
		root := listRepo(t)
		tip := listCommitBranch(t, root, "feat/task")
		listWrite(t, root, "git-task", map[string]string{
			"ingest.md":    listIngest("git-task", "Git"),
			"research.md":  listResearch("git-task", "pass", 0, 0),
			"plan.md":      listPlan("git-task", "approved", 0),
			"implement.md": listImplement("git-task", "complete", "pass", "feat/task"),
			"verify.md":    listVerifyGo("git-task", tip[:7]),
		})
		logPath := listInstallFakeGit(t)
		lst := app.NewTaskList(root)

		got, err := lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, artifact.PhasePR, listOnly(t, got, "git-task").Phase)
		initialCalls := countGitLines(t, logPath)
		assert.Greater(t, initialCalls, 0)

		resetLog(t, logPath)
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 0, countGitLines(t, logPath), "second read without a change calls no git")
		assert.Equal(t, artifact.PhasePR, listOnly(t, got, "git-task").Phase)

		runGit(t, root, "checkout", "feat/task")
		runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "two")
		resetLog(t, logPath)
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, countGitLines(t, logPath), "a commit calls git once")
		assert.Equal(t, artifact.PhaseVerify, listOnly(t, got, "git-task").Phase)

		resetLog(t, logPath)
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 0, countGitLines(t, logPath))
		assert.Equal(t, artifact.PhaseVerify, listOnly(t, got, "git-task").Phase)

		runGit(t, root, "pack-refs", "--all")
		resetLog(t, logPath)
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, countGitLines(t, logPath), "a packed branch calls git once")
		packed := listOnly(t, got, "git-task")
		assert.Equal(t, app.GroupNeedsYou, packed.Group)
		assert.Equal(t, artifact.PhaseVerify, packed.Phase)

		runGit(t, root, "update-ref", "-d", "refs/heads/feat/task")
		resetLog(t, logPath)
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, countGitLines(t, logPath), "a deleted branch calls git once")
		deleted := listOnly(t, got, "git-task")
		assert.Equal(t, "branch missing", deleted.Need)
		assert.Equal(t, artifact.PhaseVerify, deleted.Phase)
	})

	t.Run("without implement", func(t *testing.T) {
		root := t.TempDir()
		listWrite(t, root, "plain-task", map[string]string{
			"ingest.md": listIngest("plain-task", "Plain"),
		})
		logPath := listInstallFakeGit(t)

		got := listRead(t, root)

		require.Len(t, got, 1)
		assert.Equal(t, 0, countGitLines(t, logPath))
	})
}

func TestTaskListReadsFiftyTasks(t *testing.T) {
	root := listRepo(t)
	listCommitBranch(t, root, "feat/fifty")
	for i := range 50 {
		id := fmt.Sprintf("task-%02d", i)
		listWrite(t, root, id, map[string]string{
			"ingest.md":    listIngest(id, "Task"),
			"research.md":  listResearch(id, "pass", 0, 0),
			"plan.md":      listPlan(id, "approved", 0),
			"implement.md": listImplement(id, "complete", "pass", "feat/fifty"),
			"verify.md":    listVerifySkipped(id),
			"pr.md":        listPRComplete(id),
		})
	}
	lst := app.NewTaskList(root)

	start := time.Now()
	got, err := lst.Read(context.Background())
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Len(t, got, 50)
	assert.Less(t, elapsed, time.Second)
}

func listInstallFakeGit(t *testing.T) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "git.log")
	script := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %q\nexec %q \"$@\"\n", logPath, realGit)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func countGitLines(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	require.NoError(t, err)
	return strings.Count(string(data), "\n")
}

func resetLog(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, nil, 0o644))
}
