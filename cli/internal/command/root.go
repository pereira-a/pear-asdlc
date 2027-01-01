// Package command holds the Cobra commands of pear.
package command

import (
	"context"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/tui"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// NewRoot returns the pear command. Without arguments, it opens the task list
// in a terminal and prints its usage otherwise.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:          "pear",
		Short:        "Run the pear-asdlc pipeline",
		Long:         "pear runs the pear-* skills in order and stops when a gate needs you.\n\nThe command pear run runs the phases of a task with pi, in one headless session for each phase.\n\nWithout arguments, pear opens the list of tasks in a terminal.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if ui.IsTerminal(cmd.InOrStdin()) && ui.IsTerminal(cmd.OutOrStdout()) {
				return openTasks(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
			}
			return cmd.Help()
		},
	}
	root.AddCommand(newStatus(), newRun(), newShow(), newFeedback())
	return root
}

// findProject returns the project root of the current working directory.
func findProject() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	return artifact.FindRoot(wd)
}

// openTasks opens the task list of the project in a terminal.
func openTasks(ctx context.Context, in io.Reader, out io.Writer, options ...tea.ProgramOption) error {
	root, err := findProject()
	if err != nil {
		return err
	}
	return tui.Run(ctx, root, in, out, options...)
}

// resolveTask returns the project root and the task folder of taskID.
// When create is true it creates the task folder first.
func resolveTask(taskID string, create bool) (root, dir string, err error) {
	root, err = findProject()
	if err != nil {
		return "", "", err
	}
	if create {
		dir, err = artifact.CreateTaskDir(root, taskID)
	} else {
		dir, err = artifact.TaskDir(root, taskID)
	}
	if err != nil {
		return "", "", err
	}
	return root, dir, nil
}
