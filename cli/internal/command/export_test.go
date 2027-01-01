package command

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// RunInTerminal runs the task of runner with the printer and input of a caller.
func RunInTerminal(ctx context.Context, runner *run.Runner, printer *ui.Printer, in io.Reader) error {
	return newConversation(runner, printer, in).run(ctx)
}

// OpenTasks opens the task list in a terminal for tests.
func OpenTasks(ctx context.Context, in io.Reader, out io.Writer, options ...tea.ProgramOption) error {
	return openTasks(ctx, in, out, options...)
}
