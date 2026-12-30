package command_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
)

type brokenStdout struct{}

func (brokenStdout) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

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
