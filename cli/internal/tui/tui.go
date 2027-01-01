// Package tui shows the list of tasks in a full-screen terminal.
package tui

import (
	"context"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

// Run opens the task list in the terminal and runs until the user quits or the
// context is cancelled.
func Run(ctx context.Context, root string, in io.Reader, out io.Writer, options ...tea.ProgramOption) error {
	st := newStyles(os.Getenv("NO_COLOR") == "")
	list := app.NewTaskList(root)
	model := newRoot(ctx, root, list, st)
	_, err := newProgram(model, in, out, options...).Run()
	return err
}

// newProgram makes the Bubble Tea program for the root model.
func newProgram(m *rootModel, in io.Reader, out io.Writer, options ...tea.ProgramOption) *tea.Program {
	opts := []tea.ProgramOption{
		tea.WithContext(m.ctx),
		tea.WithInput(in),
		tea.WithOutput(out),
	}
	opts = append(opts, options...)
	return tea.NewProgram(m, opts...)
}
