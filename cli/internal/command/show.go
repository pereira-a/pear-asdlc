package command

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// newShow returns the show command.
func newShow() *cobra.Command {
	var full bool
	var openArtifact bool
	cmd := &cobra.Command{
		Use:   "show <task-id> <phase>",
		Short: "Show the result of one phase of a task",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			phase, err := artifact.ParsePhase(args[1])
			if err != nil {
				return err
			}
			wd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("get working directory: %w", err)
			}
			root, err := artifact.FindRoot(wd)
			if err != nil {
				return err
			}
			dir, err := artifact.TaskDir(root, args[0])
			if err != nil {
				return err
			}
			if openArtifact {
				return run.OpenArtifact(cmd.Context(), dir, phase)
			}
			view, err := run.Show(cmd.Context(), root, dir, phase, full)
			if err != nil {
				return err
			}
			return ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr()).View(view)
		},
	}
	cmd.Flags().BoolVar(&full, "full", false, "show the complete artifact")
	cmd.Flags().BoolVar(&openArtifact, "open-artifact", false, "open the artifact in your editor")
	cmd.MarkFlagsMutuallyExclusive("full", "open-artifact")
	return cmd
}
