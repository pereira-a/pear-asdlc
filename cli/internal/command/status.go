package command

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

// newStatus returns the status command.
func newStatus() *cobra.Command {
	return &cobra.Command{
		Use:   "status <task-id>",
		Short: "Show the state of a task and the next action",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, dir, err := resolveTask(args[0], false)
			if err != nil {
				return err
			}
			return printStatus(cmd, app.New(&run.Runner{Root: root, Dir: dir, TaskID: args[0]}))
		},
	}
}

// printStatus prints the status of the task of a to stdout.
func printStatus(cmd *cobra.Command, a *app.App) error {
	runText, running, err := a.RunLine()
	if err != nil {
		return err
	}
	if !running {
		runText = ""
	}
	task, status, notCompared, err := a.State(cmd.Context())
	if err != nil {
		if running {
			if _, writeErr := fmt.Fprint(cmd.OutOrStdout(), formatStatusHead(a.TaskID(), runText)); writeErr != nil {
				return writeErr
			}
		}
		return err
	}
	_, err = fmt.Fprint(cmd.OutOrStdout(), formatStatus(task.ID, status, notCompared, runText))
	return err
}

// formatStatusHead gives the task and run lines of pear status.
func formatStatusHead(taskID, runText string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Task: %s\n", taskID)
	if runText != "" {
		fmt.Fprintf(&b, "Runs:   %s\n", runText)
	}
	return b.String()
}

// formatStatus gives the text that pear status prints. runText is empty when
// no agent works on the task.
func formatStatus(taskID string, status pipeline.Status, notCompared, runText string) string {
	var b strings.Builder
	b.WriteString(formatStatusHead(taskID, runText))
	b.WriteString("\n")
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
	if notCompared != "" {
		fmt.Fprintf(&b, "Spec:   not compared: %s\n", notCompared)
	}
	return b.String()
}
