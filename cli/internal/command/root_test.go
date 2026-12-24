package command_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
)

func TestRootWithoutArgumentsPrintsUsage(t *testing.T) {
	stdout, stderr, err := run(t)

	require.NoError(t, err)
	assert.Contains(t, stdout, "Usage:\n  pear")
	assert.Empty(t, stderr)
}

func TestRootRejectsUnknownArgument(t *testing.T) {
	stdout, stderr, err := run(t, "unknown")

	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `unknown command "unknown"`)
}

// run executes pear with args and returns what it wrote.
func run(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var out, errOut bytes.Buffer
	root := command.NewRoot()
	// Cobra reads os.Args when the arguments are nil.
	root.SetArgs(append([]string{}, args...))
	root.SetOut(&out)
	root.SetErr(&errOut)
	err = root.Execute()

	return out.String(), errOut.String(), err
}
