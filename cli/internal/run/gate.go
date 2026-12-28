package run

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// gate shows a gate, reads the choice of the user and does the choice.
func (r *Runner) gate(ctx context.Context, in *bufio.Reader, task artifact.Task, action pipeline.Action) error {
	r.showGate(task, action)
	for {
		fmt.Fprintln(r.Out, "  1) approve")
		fmt.Fprintln(r.Out, "  q) quit")
		line, err := readLine(in)
		if err != nil {
			return errors.New("stopped: the task waits for you")
		}
		switch strings.TrimSpace(line) {
		case "q":
			return errors.New("stopped: the task waits for you")
		case "1":
			return r.approve(ctx, action)
		}
	}
}

// approve writes the plan approval when the next action did not change.
func (r *Runner) approve(ctx context.Context, action pipeline.Action) error {
	_, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if status.Next != action {
		return nil
	}
	return artifact.SetReview(r.Dir, artifact.ReviewApproved)
}

// showGate writes the summary, the reason, the path and the sections of the gate.
func (r *Runner) showGate(task artifact.Task, action pipeline.Action) {
	fmt.Fprintf(r.Out, "%s\n", action.Summary)
	fmt.Fprintf(r.Out, "Reason: %s\n", action.Reason)
	path := filepath.Join(r.Dir, string(action.Phase)+".md")
	fmt.Fprintf(r.Out, "Artifact: %s\n", path)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, heading := range gateSections(action.Gate) {
		section := artifact.Section(data, heading)
		if section == "" {
			continue
		}
		fmt.Fprintf(r.Out, "\n## %s\n\n%s\n", heading, section)
	}
	if action.Gate == pipeline.GateQuestions {
		research, err := os.ReadFile(filepath.Join(r.Dir, "research.md"))
		if err != nil {
			return
		}
		if section := artifact.Section(research, "Assumptions check"); section != "" {
			fmt.Fprintf(r.Out, "\n## Assumptions check (research.md)\n\n%s\n", section)
		}
	}
}

// gateSections returns the headings of the artifact that a gate shows.
func gateSections(gate pipeline.GateKind) []string {
	switch gate {
	case pipeline.GateQuestions:
		return []string{"Open questions"}
	case pipeline.GatePlanReview:
		return []string{"Summary", "Approach", "Decisions for review"}
	case pipeline.GateFailed:
		return []string{"Summary", "Gate", "Deviations"}
	case pipeline.GateNoGo, pipeline.GateRepeatedNoGo:
		return []string{"Findings"}
	case pipeline.GateFinalReview:
		return []string{"Summary", "Findings"}
	default:
		return nil
	}
}

// readLine reads one line from in. It returns io.EOF at the end of the input.
func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return line, nil
}
