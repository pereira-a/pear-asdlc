package command

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// newFeedback returns the feedback command.
func newFeedback() *cobra.Command {
	var text string
	cmd := &cobra.Command{
		Use:   "feedback <task-id> <phase>",
		Short: "Send feedback to one phase of a task and stop",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, dir, err := resolveTask(args[0], false)
			if err != nil {
				return err
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			runner := &run.Runner{Root: root, Dir: dir, TaskID: args[0], Config: cfg}
			conversation := newConversation(runner, ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr()), cmd.InOrStdin())
			err = conversation.report(conversation.feedback(cmd.Context(), artifact.Phase(args[1]), text, !cmd.Flags().Changed("text")))
			if err != nil {
				cmd.SilenceErrors = true
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout()); err != nil {
				return err
			}
			return printStatus(cmd, conversation.app)
		},
	}
	cmd.Flags().StringVar(&text, "text", "", "feedback text; without it, pear asks for the text")
	return cmd
}
