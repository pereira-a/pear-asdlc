// Package command holds the Cobra commands of pear.
package command

import "github.com/spf13/cobra"

// NewRoot returns the pear command. Without arguments, it prints its usage.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:          "pear",
		Short:        "Run the pear-asdlc pipeline",
		Long:         "pear runs the pear-* skills in order and stops when a gate needs you.\n\nIt is in development. For now, it can only show the status of a task.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.AddCommand(newStatus())
	return root
}
