package command

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

// newRun returns the run command.
func newRun() *cobra.Command {
	return &cobra.Command{
		Use:   "run <task-id> <spec-link>",
		Short: "Run the phases of a task with pi and stop at each gate",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			wd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("get working directory: %w", err)
			}
			root, err := artifact.FindRoot(wd)
			if err != nil {
				return err
			}
			dir, err := artifact.CreateTaskDir(root, args[0])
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
			runner := &run.Runner{
				Root:   root,
				Dir:    dir,
				TaskID: args[0],
				Spec:   spec,
				Config: cfg,
				In:     cmd.InOrStdin(),
				Out:    cmd.OutOrStdout(),
				Err:    cmd.ErrOrStderr(),
			}
			return runner.Run(cmd.Context())
		},
	}
}
