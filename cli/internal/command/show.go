package command

import (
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
			root, dir, err := resolveTask(args[0], false)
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
			printer := ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr())
			printer.View(view)
			return printer.Err()
		},
	}
	cmd.Flags().BoolVar(&full, "full", false, "show the complete artifact")
	cmd.Flags().BoolVar(&openArtifact, "open-artifact", false, "open the artifact in your editor")
	cmd.MarkFlagsMutuallyExclusive("full", "open-artifact")
	return cmd
}
