package runstate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestStateFile(t *testing.T) {
	dir := t.TempDir()
	started := time.Date(2027, 1, 2, 9, 12, 3, 120_000_000, time.UTC)
	ended := time.Date(2027, 1, 2, 9, 36, 9, 500_000_000, time.UTC)

	cases := []struct {
		name  string
		state runstate.State
		keys  []string
		gone  []string
	}{
		{
			name: "running",
			state: runstate.State{
				Phase: "implement", PID: 4242, PIDStart: "1234567",
				AgentPID: 4250, AgentPIDStart: "1234590",
				StartedAt: started, Log: "logs/implement-20270102T091203.120Z.jsonl",
				Spec: "/home/me/project/specs/M9.md",
			},
			keys: []string{"phase", "pid", "pid_start", "agent_pid", "agent_pid_start", "started_at", "log", "spec"},
			gone: []string{"ended_at", "result", "reason"},
		},
		{
			name: "ended",
			state: runstate.State{
				Phase: "implement", PID: 4242, StartedAt: started,
				EndedAt: ended, Result: runstate.ResultEnded,
			},
			keys: []string{"phase", "pid", "started_at", "ended_at", "result"},
			gone: []string{"agent_pid", "reason"},
		},
		{
			name: "failed",
			state: runstate.State{
				Phase: "implement", PID: 4242, StartedAt: started,
				EndedAt: ended, Result: runstate.ResultFailed,
				Reason: "pi did not change implement.md",
			},
			keys: []string{"phase", "pid", "started_at", "ended_at", "result", "reason"},
			gone: []string{"agent_pid"},
		},
		{
			name: "stopped",
			state: runstate.State{
				Phase: "verify", PID: 4242, StartedAt: started,
				EndedAt: ended, Result: runstate.ResultStopped,
			},
			keys: []string{"phase", "started_at", "ended_at", "result"},
			gone: []string{"reason"},
		},
		{
			name:  "empty phase",
			state: runstate.State{PID: 7, StartedAt: started},
			keys:  []string{"phase", "pid", "started_at"},
			gone:  []string{"agent_pid", "log", "ended_at", "result", "reason"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, runstate.Write(dir, tc.state))
			data, err := os.ReadFile(filepath.Join(dir, "run.json"))
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, json.Unmarshal(data, &got))
			for _, key := range tc.keys {
				assert.Contains(t, got, key)
			}
			for _, key := range tc.gone {
				assert.NotContains(t, got, key)
			}
			assert.Contains(t, string(data), `"started_at": "2027-01-02T09:12:03.12Z"`)

			state, ok, err := runstate.Read(dir)
			require.NoError(t, err)
			require.True(t, ok)
			assert.Equal(t, tc.state, state)
		})
	}
}

func TestStateReadMissingAndBroken(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		state, ok, err := runstate.Read(t.TempDir())
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Equal(t, runstate.State{}, state)
	})
	t.Run("wrong json is missing", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "run.json"), []byte("{not json"), 0o644))
		state, ok, err := runstate.Read(dir)
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Equal(t, runstate.State{}, state)
	})
}

func TestStateWriteLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, runstate.Write(dir, runstate.State{Phase: "plan"}))
	require.NoError(t, runstate.Write(dir, runstate.State{Phase: "implement"}))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "run.json", entries[0].Name())
}

func TestStateFileHasOneLinePerField(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, runstate.Write(dir, runstate.State{Phase: "plan"}))
	data, err := os.ReadFile(filepath.Join(dir, "run.json"))
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(string(data), "\n"))
	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, map[string]any{"phase": "plan"}, got)
}
