package command_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
)

type brokenStdout struct{}

func (brokenStdout) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// breakingStdout works until its text contains the end of the gate choices,
// then fails on each write.
type breakingStdout struct {
	buf    bytes.Buffer
	broken bool
}

func (w *breakingStdout) Write(p []byte) (int, error) {
	if w.broken {
		return 0, errors.New("no space left on device")
	}
	n, err := w.buf.Write(p)
	if strings.Contains(w.buf.String(), "q) quit") {
		w.broken = true
	}
	return n, err
}

func TestRunPrintsWriteErrorOfStdout(t *testing.T) {
	root := setupRunRepo(t)
	newFakePi(t)
	writeArtifact(t, filepath.Join(runTaskDir(root), "ingest.md"), ingestBlocked(runTaskID))
	var errOut bytes.Buffer
	cmd := command.NewRoot()
	cmd.SetArgs([]string{"run", runTaskID, writeSpec(t)})
	cmd.SetIn(strings.NewReader("q\n"))
	cmd.SetOut(brokenStdout{})
	cmd.SetErr(&errOut)
	require.Error(t, cmd.Execute())
	require.Contains(t, errOut.String(), "no space left on device")
}

func TestRunStopsWhenTerminalFailsAfterGate(t *testing.T) {
	cases := []struct {
		name       string
		input      string
		sessions   int
		wantPrompt string
	}{
		{
			name:       "no phase starts after the failure",
			input:      "1\n",
			sessions:   1,
			wantPrompt: "/skill:pear-implement",
		},
		{
			name:     "no feedback is read after the failure",
			input:    "2\ntext\n",
			sessions: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setupRunRepo(t)
			specPath := writeSpec(t)
			dir := runTaskDir(root)
			writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
			writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
			writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
			writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
			var fake *fakePi
			if tc.sessions > 0 {
				implement := settledEvents + writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
				fake = newFakePi(t, implement)
			} else {
				fake = newFakePi(t)
			}
			var errOut bytes.Buffer
			cmd := command.NewRoot()
			cmd.SetArgs([]string{"run", runTaskID, specPath})
			cmd.SetIn(strings.NewReader(tc.input))
			cmd.SetOut(&breakingStdout{})
			cmd.SetErr(&errOut)

			require.Error(t, cmd.Execute())
			assert.Equal(t, tc.sessions, fake.sessionCount())
			if tc.wantPrompt != "" {
				assert.Contains(t, fake.args(1)[4], tc.wantPrompt)
			}
			assert.Equal(t, 1, strings.Count(errOut.String(), "no space left on device"))
		})
	}
}
