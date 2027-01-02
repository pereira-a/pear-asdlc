package command_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func readSessionJSONMaps(t *testing.T, dir string) []map[string]any {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "logs"))
	require.NoError(t, err)
	type named struct {
		name    string
		started string
		data    map[string]any
	}
	var files []named
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".live.json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "logs", name))
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(data, &m))
		started, _ := m["started_at"].(string)
		files = append(files, named{name: name, started: started, data: m})
	}
	slices.SortFunc(files, func(a, b named) int {
		if a.started != b.started {
			return strings.Compare(a.started, b.started)
		}
		return strings.Compare(a.name, b.name)
	})
	result := make([]map[string]any, 0, len(files))
	for _, file := range files {
		m := file.data
		if _, ok := m["started_at"]; ok {
			m["started_at"] = "<time>"
		}
		if _, ok := m["ended_at"]; ok {
			m["ended_at"] = "<time>"
		}
		result = append(result, m)
	}
	return result
}

func TestSessionsFirstRunRetryAndFeedback(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	ingest := ingestDone(runTaskID, 1)
	research := researchDone(runTaskID, 1)
	plan1 := planPending(runTaskID, 1, 1)
	planApproved1 := planApproved(runTaskID, 1, 1)
	implement := implementComplete(runTaskID, 1, 1)
	verify := verifyNoGo(runTaskID, 1, 1, 1, "implement")
	plan2 := planPending(runTaskID, 2, 1)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingest)
	writeArtifact(t, filepath.Join(dir, "research.md"), research)

	first := settledEvents + writeScript(filepath.Join(dir, "plan.md"), plan1)
	failed := failedEvents
	feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), plan2)
	newFakePi(t, first, failed, feedback)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved1)
	writeArtifact(t, filepath.Join(dir, "implement.md"), implement)
	writeArtifact(t, filepath.Join(dir, "verify.md"), verify)

	_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "model failed")

	_, _, err = runPear(t, "", "feedback", runTaskID, "plan", "--text", "feedback text")
	require.NoError(t, err)

	fp := func(phase artifact.Phase, content string) string {
		return artifact.Fingerprint(phase, []byte(content))
	}
	ingestFP := fp(artifact.PhaseIngest, ingest)
	researchFP := fp(artifact.PhaseResearch, research)
	planApprovedFP := fp(artifact.PhasePlan, planApproved1)
	implementFP := fp(artifact.PhaseImplement, implement)
	verifyFP := fp(artifact.PhaseVerify, verify)

	got := readSessionJSONMaps(t, dir)
	want := []map[string]any{
		{
			"phase": "plan", "why": "first_run", "model": "anthropic/claude-opus-5-6",
			"started_at": "<time>", "ended_at": "<time>", "result": "finished",
			"version": float64(1),
			"fingerprints": map[string]any{
				"ingest.md": ingestFP, "research.md": researchFP,
			},
			"fingerprint_after": fp(artifact.PhasePlan, plan1),
		},
		{
			"phase": "implement", "why": "retry", "model": "deepseek/deepseek-flash",
			"started_at": "<time>", "ended_at": "<time>", "result": "failed",
			"reason":  `pi: the assistant message has stopReason "error": model failed`,
			"version": float64(1),
			"fingerprints": map[string]any{
				"ingest.md": ingestFP, "research.md": researchFP,
				"plan.md": planApprovedFP, "implement.md": implementFP, "verify.md": verifyFP,
			},
			"fingerprint_after": implementFP,
		},
		{
			"phase": "plan", "why": "feedback", "model": "anthropic/claude-opus-5-6",
			"started_at": "<time>", "ended_at": "<time>", "result": "finished",
			"feedback": "feedback text",
			"version":  float64(2),
			"fingerprints": map[string]any{
				"ingest.md": ingestFP, "research.md": researchFP,
				"plan.md": planApprovedFP, "implement.md": implementFP, "verify.md": verifyFP,
			},
			"fingerprint_after": fp(artifact.PhasePlan, plan2),
		},
	}
	assert.Equal(t, want, got)
}

func TestSessionWhyValues(t *testing.T) {
	t.Run("input changed", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 2))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 2))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 2))
		newFakePi(t, plan)

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		sessions, err := runstate.Sessions(dir)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, "input_changed", sessions[0].Why)
	})

	t.Run("resumed after failed", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		newFakePi(t, failedEvents, plan)

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
		require.Error(t, err)
		_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)
		require.Error(t, err)

		sessions, err := runstate.Sessions(dir)
		require.NoError(t, err)
		require.Len(t, sessions, 2)
		assert.Equal(t, runstate.SessionFailed, sessions[0].Result)
		assert.Equal(t, "resumed", sessions[1].Why)
		assert.Equal(t, runstate.SessionFinished, sessions[1].Result)
	})

	t.Run("skip verify", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
		verify := settledEvents + writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
		newFakePi(t, verify)

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath, "--skip-verify")

		require.Error(t, err)
		sessions, err := runstate.Sessions(dir)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, "skip_verify", sessions[0].Why)
	})

	t.Run("verify again", func(t *testing.T) {
		root, _, _, user := setupCommitTask(t, true)
		specPath := writeSpec(t)
		verifyContent := fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: 2\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nverified_commit: %s\n---\n", runTaskID, user[:7])
		verify := settledEvents +
			writeScript(filepath.Join(runTaskDir(root), "verify.md"), verifyContent)
		newFakePi(t, verify)

		_, _, err := runPear(t, "2\n", "run", runTaskID, specPath)

		require.Error(t, err)
		sessions, err := runstate.Sessions(runTaskDir(root))
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, "verify_again", sessions[0].Why)
	})

	t.Run("open pull request", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		path := filepath.Join(dir, "pr.md")
		open := settledEvents +
			sedPR(path, "s|^status: .*|status: complete|") +
			sedPR(path, "s|^pr_url:.*|pr_url: https://example.com/pr/7|")
		newFakePi(t, open)

		_, _, err := runPear(t, "1\n", "run", runTaskID, specPath)

		require.NoError(t, err)
		sessions, err := runstate.Sessions(dir)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, "open_pr", sessions[0].Why)
		assert.Equal(t, "finished", sessions[0].Result)
	})
}

func TestSessionWhyResumedAfterStopped(t *testing.T) {
	root, dir, specPath := setupPlanRunTask(t)
	stateDir := t.TempDir()
	waiting := filepath.Join(stateDir, "waiting")
	waitScript := "trap 'exit 0' TERM INT HUP\necho waiting > " + waiting + "\nwhile true; do sleep 0.05; done\n"
	plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	newFakePi(t, waitScript, plan)

	p := startPearProcess(t, root, "q\n", "run", runTaskID, specPath)
	waitForFile(t, waiting)
	require.NoError(t, p.cmd.Process.Signal(syscall.SIGINT))
	_ = p.wait(t, 10*time.Second)
	require.Eventually(t, func() bool {
		held, err := runstate.Held(dir)
		return err == nil && !held
	}, 3*time.Second, 10*time.Millisecond)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	assert.Equal(t, runstate.SessionStopped, sessions[0].Result)
	assert.Equal(t, "resumed", sessions[1].Why)
	assert.Equal(t, runstate.SessionFinished, sessions[1].Result)
}

func TestSessionCommitsDuringARealRun(t *testing.T) {
	root := setupRunRepo(t)
	base := commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "other")
	commitRunFile(t, root, "other.txt", "other")
	runGit(t, root, "checkout", "-b", "feat/task-one", base)
	runGit(t, root, "checkout", "main")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 1, base[:7]))
	time.Sleep(1100 * time.Millisecond)
	hashes := filepath.Join(t.TempDir(), "hashes")
	gitID := "-c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false"
	script := strings.Join([]string{
		`echo a > agent1.txt && git add agent1.txt && git ` + gitID + ` commit -m "feat: agent work"`,
		`echo "agent1=$(git rev-parse HEAD)" >> ` + hashes,
		`echo h > human.txt && git add human.txt && env -u GIT_REFLOG_ACTION git ` + gitID + ` commit -m "human work"`,
		`echo "human=$(git rev-parse HEAD)" >> ` + hashes,
		`echo b > amend.txt && git add amend.txt && git ` + gitID + ` commit -m "to amend"`,
		`echo "pre_amend=$(git rev-parse HEAD)" >> ` + hashes,
		`echo b2 > amend.txt && git add amend.txt && git ` + gitID + ` commit --amend -m "amended by agent"`,
		`echo "amended=$(git rev-parse HEAD)" >> ` + hashes,
		`git checkout "$(grep '^agent1=' ` + hashes + ` | cut -d= -f2)"`,
		`git checkout feat/task-one`,
		`git ` + gitID + ` merge --no-ff other -m "Merge other"`,
		`echo "merge=$(git rev-parse HEAD)" >> ` + hashes,
		`echo c > multi.txt && git add multi.txt && git ` + gitID + ` commit -m "multi line one" -m "body line"`,
		`echo "multi=$(git rev-parse HEAD)" >> ` + hashes,
		settledEvents +
			writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1)),
	}, "\n")
	newFakePi(t, script)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	data, err := os.ReadFile(hashes)
	require.NoError(t, err)
	want := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		key, value, ok := strings.Cut(line, "=")
		require.True(t, ok)
		want[key] = value
	}
	require.Contains(t, want, "merge")
	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	agents := map[string]bool{}
	var humanCommits []string
	for _, commit := range sessions[0].Commits {
		agents[commit.Hash] = commit.Agent
		if !commit.Agent {
			humanCommits = append(humanCommits, commit.Hash)
		}
	}
	assert.True(t, agents[want["agent1"]])
	assert.True(t, agents[want["pre_amend"]])
	assert.True(t, agents[want["amended"]])
	assert.True(t, agents[want["merge"]])
	assert.True(t, agents[want["multi"]])
	assert.False(t, agents[want["human"]])
	assert.Equal(t, []string{want["human"]}, humanCommits)
	assert.NotContains(t, agents, base)
}

func crashScript(hashes, ready string) string {
	return `cat <<'EVENTS'
{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
EVENTS
echo work > work.txt
git add work.txt
git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m "agent: work"
git rev-parse HEAD > ` + hashes + `
echo ready > ` + ready + `
sleep 10
`
}

func startCrashSession(t *testing.T) (root, dir, specPath, hashFile string) {
	t.Helper()
	root, dir, specPath = setupPlanRunTask(t)
	stateDir := t.TempDir()
	hashFile = filepath.Join(stateDir, "hash")
	ready := filepath.Join(stateDir, "ready")
	plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	newFakePi(t, crashScript(hashFile, ready), plan)
	p := startPearProcess(t, root, "", "run", runTaskID, specPath)
	waitForFile(t, ready)
	require.NoError(t, syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL))
	_ = p.wait(t, 5*time.Second)
	require.Eventually(t, func() bool {
		held, err := runstate.Held(dir)
		return err == nil && !held
	}, 3*time.Second, 10*time.Millisecond)
	return root, dir, specPath, hashFile
}

func TestKilledPearCompletesSessionCommits(t *testing.T) {
	checkCrashedSession := func(t *testing.T, dir, hashFile string) {
		t.Helper()
		hashData, err := os.ReadFile(hashFile)
		require.NoError(t, err)
		hash := strings.TrimSpace(string(hashData))
		sessions, err := runstate.Sessions(dir)
		require.NoError(t, err)
		var crashed *runstate.Session
		for i := range sessions {
			if sessions[i].EndedAt.IsZero() && sessions[i].Phase == "plan" && sessions[i].Why == "first_run" {
				crashed = &sessions[i]
				break
			}
		}
		require.NotNil(t, crashed)
		assert.Empty(t, crashed.Result)
		require.Len(t, crashed.Commits, 1)
		assert.Equal(t, hash, crashed.Commits[0].Hash)
		assert.True(t, crashed.Commits[0].Agent)
	}

	t.Run("with pear run", func(t *testing.T) {
		root, dir, specPath, hashFile := startCrashSession(t)
		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
		require.Error(t, err)
		checkCrashedSession(t, dir, hashFile)
		sessions, err := runstate.Sessions(dir)
		require.NoError(t, err)
		require.Len(t, sessions, 2)
		assert.Equal(t, "resumed", sessions[1].Why)
		_ = root
	})

	t.Run("with the list reader", func(t *testing.T) {
		root, dir, _, hashFile := startCrashSession(t)
		_, err := app.NewTaskList(root).Read(context.Background())
		require.NoError(t, err)
		checkCrashedSession(t, dir, hashFile)
		state, ok, err := runstate.Read(dir)
		require.NoError(t, err)
		require.True(t, ok)
		assert.True(t, state.EndedAt.IsZero())
		assert.Empty(t, state.Result)
	})
}
