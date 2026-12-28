package command

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// newStatus returns the status command.
func newStatus() *cobra.Command {
	return &cobra.Command{
		Use:   "status <task-id>",
		Short: "Show the state of a task and the next action",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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
			task, err := artifact.Load(dir)
			if err != nil {
				return err
			}
			branchTip := ""
			if task.Implement != nil {
				branchTip, err = git.BranchTip(cmd.Context(), root, task.Implement.Branch)
				if err != nil {
					return err
				}
			}
			status := pipeline.Evaluate(task, branchTip)
			_, err = fmt.Fprint(cmd.OutOrStdout(), formatStatus(task.ID, status))
			return err
		},
	}
}

// formatStatus gives the text that pear status prints.
func formatStatus(taskID string, status pipeline.Status) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Task: %s\n\n", taskID)
	fmt.Fprintf(&b, "%-11s%-9s%s\n", "PHASE", "VERSION", "STATE")
	for _, phase := range status.Phases {
		version := "-"
		if phase.Version > 0 {
			version = fmt.Sprintf("%d", phase.Version)
		}
		fmt.Fprintf(&b, "%-11s%-9s%s\n", phase.Phase, version, phase.State)
	}
	b.WriteString("\n")
	summary := status.Next.Summary
	if status.Next.Kind == pipeline.ActionAsk {
		summary = "needs you: " + summary
	}
	fmt.Fprintf(&b, "Next:   %s\n", summary)
	fmt.Fprintf(&b, "Reason: %s\n", status.Next.Reason)
	return b.String()
}
