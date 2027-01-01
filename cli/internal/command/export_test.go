package command

import (
	"context"
	"io"

	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// RunInTerminal runs the task of runner with the printer and input of a caller.
func RunInTerminal(ctx context.Context, runner *run.Runner, printer *ui.Printer, in io.Reader) error {
	runner.In = in
	runner.UI = printer
	runner.Progress = &progress{ui: printer}
	return runner.Run(ctx)
}
