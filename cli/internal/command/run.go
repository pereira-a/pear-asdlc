package command

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/config"
)

// newRun returns the run command.
func newRun() *cobra.Command {
	var skipVerify bool
	cmd := &cobra.Command{
		Use:   "run <task-id> <spec-link>",
		Short: "Run the phases of a task with pi and stop at each gate",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, dir, err := resolveTask(args[0], true)
			if err != nil {
				return err
			}
			spec, err := filepath.Abs(args[1])
			if err != nil {
				return fmt.Errorf("resolve spec path %s: %w", args[1], err)
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			runner := newRunner(cmd, root, dir, args[0], cfg)
			runner.Spec = spec
			runner.SkipVerify = skipVerify
			cmd.SilenceErrors = true
			return runner.Run(cmd.Context())
		},
	}
	cmd.Flags().BoolVar(&skipVerify, "skip-verify", false, "replace the next run of verify with a skip")
	return cmd
}
