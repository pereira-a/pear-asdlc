package runstate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestSessionFile(t *testing.T) {
	dir := t.TempDir()
	started := time.Date(2027, 1, 2, 9, 12, 3, 120_000_000, time.UTC)
	ended := time.Date(2027, 1, 2, 9, 36, 9, 500_000_000, time.UTC)

	t.Run("complete session", func(t *testing.T) {
		path := filepath.Join(dir, "logs", "implement-1.json")
		session := runstate.Session{
			Phase: "implement", Why: "retry", Model: "deepseek/deepseek-flash",
			StartedAt: started, EndedAt: ended, Result: runstate.SessionFinished,
			Version:          3,
			Fingerprints:     map[string]string{"ingest.md": "sha256:a", "plan.md": "sha256:b"},
			FingerprintAfter: "sha256:c",
			Commits:          []runstate.SessionCommit{{Hash: "abc", Agent: true}},
		}
		require.NoError(t, runstate.WriteSession(path, session))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal(data, &got))
		assert.Contains(t, string(data), `"started_at": "2027-01-02T09:12:03.12Z"`)
		assert.Contains(t, string(data), `"ended_at": "2027-01-02T09:36:09.5Z"`)
		for _, key := range []string{
			"phase", "why", "model", "started_at", "ended_at", "result", "version",
			"fingerprints", "fingerprint_after", "commits",
		} {
			assert.Contains(t, got, key)
		}
		assert.NotContains(t, got, "reason")
		assert.NotContains(t, got, "feedback")

		read, ok, err := runstate.ReadSession(path)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, session.StartedAt, read.StartedAt.UTC())
		assert.Equal(t, session.Result, read.Result)
		assert.Equal(t, session.FingerprintAfter, read.FingerprintAfter)
		assert.Equal(t, session.Commits, read.Commits)
	})

	t.Run("running session leaves unknowns out", func(t *testing.T) {
		path := filepath.Join(dir, "logs", "plan-1.json")
		require.NoError(t, runstate.WriteSession(path, runstate.Session{
			Phase: "plan", Why: "first_run", Model: "model", StartedAt: started,
		}))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal(data, &got))
		for _, key := range []string{"ended_at", "result", "reason", "feedback", "version", "fingerprint_after", "commits"} {
			assert.NotContains(t, got, key)
		}
		assert.Equal(t, map[string]any{}, got["fingerprints"])
	})

	t.Run("empty commits is an empty list", func(t *testing.T) {
		path := filepath.Join(dir, "logs", "pr-1.json")
		require.NoError(t, runstate.WriteSession(path, runstate.Session{
			Phase: "pr", Why: "open_pr", Model: "model", StartedAt: started,
			Commits: []runstate.SessionCommit{},
		}))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal(data, &got))
		assert.Equal(t, []any{}, got["commits"])
	})
}

func TestSessionsList(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "logs"), 0o755))
	base := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	later := base.Add(time.Hour)
	write := func(name string, session runstate.Session) {
		data, err := json.Marshal(session)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", name), data, 0o644))
	}
	write("plan-2.json", runstate.Session{Phase: "plan", Why: "feedback", StartedAt: later})
	write("plan-1.json", runstate.Session{Phase: "plan", Why: "first_run", StartedAt: base})
	write("plan-3.live.json", runstate.Session{Phase: "plan", Why: "first_run", StartedAt: base})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "broken.json"), []byte("{no"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "notes.txt"), []byte("x"), 0o644))
	// A live file that happens to parse must still be left out.
	live, err := json.Marshal(runstate.Session{Phase: "plan", Why: "first_run", StartedAt: base})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "plan-9.live.json"), live, 0o644))

	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	assert.Equal(t, []time.Time{base, later}, []time.Time{
		sessions[0].StartedAt, sessions[1].StartedAt,
	})
	assert.Equal(t, "feedback", sessions[1].Why)

	t.Run("missing logs folder is created", func(t *testing.T) {
		empty := t.TempDir()
		got, err := runstate.Sessions(empty)
		require.NoError(t, err)
		assert.Empty(t, got)
		info, err := os.Stat(filepath.Join(empty, "logs"))
		require.NoError(t, err)
		assert.True(t, info.IsDir())
	})
}

func TestSessionPath(t *testing.T) {
	assert.Equal(t, "logs/plan-1.json", runstate.SessionPath("logs/plan-1.jsonl"))
}

func TestSessionFiles(t *testing.T) {
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	require.NoError(t, os.MkdirAll(logs, 0o755))
	for _, name := range []string{"plan-2.json", "plan-1.json", "plan-1.live.json", "notes.txt", "broken.json"} {
		require.NoError(t, os.WriteFile(filepath.Join(logs, name), []byte("{}"), 0o644))
	}

	got, err := runstate.SessionFiles(dir)

	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(logs, "broken.json"),
		filepath.Join(logs, "plan-1.json"),
		filepath.Join(logs, "plan-2.json"),
	}, got)

	t.Run("missing logs folder", func(t *testing.T) {
		_, err := runstate.SessionFiles(t.TempDir())
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}
