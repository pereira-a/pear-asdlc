// Package command holds the Cobra commands of pear.
package command

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// NewRoot returns the pear command. Without arguments, it prints its usage.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:          "pear",
		Short:        "Run the pear-asdlc pipeline",
		Long:         "pear runs the pear-* skills in order and stops when a gate needs you.\n\nThe command pear run runs the phases of a task with pi, in one headless session for each phase.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.AddCommand(newStatus(), newRun(), newShow(), newFeedback())
	return root
}

// resolveTask returns the project root and the task folder of taskID.
// When create is true it creates the task folder first.
func resolveTask(taskID string, create bool) (root, dir string, err error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("get working directory: %w", err)
	}
	root, err = artifact.FindRoot(wd)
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

// newRunner returns a Runner for a task with the input and output of the command.
func newRunner(cmd *cobra.Command, root, dir, taskID string, cfg config.Config) *run.Runner {
	printer := ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr())
	return &run.Runner{
		Root:     root,
		Dir:      dir,
		TaskID:   taskID,
		Config:   cfg,
		In:       cmd.InOrStdin(),
		UI:       printer,
		Progress: &progress{ui: printer},
	}
}
