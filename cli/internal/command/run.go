package command

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// newRun returns the run command.
func newRun() *cobra.Command {
	var from string
	var skipVerify bool
	cmd := &cobra.Command{
		Use:   "run <task-id> [<spec-link>]",
		Short: "Run the phases of a task with pi and stop at each gate",
		Args: func(c *cobra.Command, args []string) error {
			if from == "" {
				return cobra.ExactArgs(2)(c, args)
			}
			return cobra.RangeArgs(1, 2)(c, args)
		},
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
			spec := ""
			if len(args) == 2 {
				spec, err = filepath.Abs(args[1])
				if err != nil {
					return fmt.Errorf("resolve spec path %s: %w", args[1], err)
				}
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			runner := &run.Runner{
				Root:       root,
				Dir:        dir,
				TaskID:     args[0],
				Spec:       spec,
				Config:     cfg,
				In:         cmd.InOrStdin(),
				UI:         ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr()),
				From:       artifact.Phase(from),
				SkipVerify: skipVerify,
			}
			cmd.SilenceErrors = true
			return runner.Run(cmd.Context())
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "open an interactive session of this phase first: ingest, research, plan or implement")
	cmd.Flags().BoolVar(&skipVerify, "skip-verify", false, "replace the next run of verify with a skip")
	return cmd
}
