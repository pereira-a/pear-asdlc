package run

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/editor"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// gate shows a gate, reads the choice of the user and does the choice.
func (r *Runner) gate(ctx context.Context, in *bufio.Reader, task artifact.Task, action pipeline.Action) error {
	artifactPath, err := r.showGate(ctx, task, action)
	if err != nil {
		return err
	}
	choices := action.Choices()
	for {
		r.UI.Info(gateLines(choices, artifactPath)...)
		if err := r.UI.Err(); err != nil {
			return err
		}
		text, err := gateText(in)
		if err != nil {
			return err
		}
		if text == "q" {
			return errStopped
		}
		if text == "o" && artifactPath != "" {
			if err := editor.Open(ctx, artifactPath); err != nil {
				r.UI.Failure(err.Error())
			}
			return nil
		}
		if choice, ok := parseChoice(text, choices); ok {
			return r.applyChoice(ctx, in, task, action, choice)
		}
	}
}

// gateLines returns the choice lines shown at a gate.
func gateLines(choices []pipeline.Choice, artifactPath string) []string {
	lines := make([]string, 0, len(choices)+2)
	for i, choice := range choices {
		lines = append(lines, fmt.Sprintf("%d) %s", i+1, choiceLabel(choice)))
	}
	if artifactPath != "" {
		lines = append(lines, "o) open "+filepath.Base(artifactPath)+" in your editor")
	}
	return append(lines, "q) quit")
}

// gateText reads one trimmed line of the gate prompt.
func gateText(in *bufio.Reader) (string, error) {
	line, err := readLine(in)
	if err != nil {
		return "", errStopped
	}
	return strings.TrimSpace(line), nil
}

// parseChoice returns the choice for one line of input.
func parseChoice(text string, choices []pipeline.Choice) (pipeline.Choice, bool) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > len(choices) {
		return pipeline.Choice{}, false
	}
	return choices[n-1], true
}

// choiceLabel returns the text of one choice.
func choiceLabel(choice pipeline.Choice) string {
	switch choice.Kind {
	case pipeline.ChoiceApprove:
		return "approve"
	case pipeline.ChoiceFeedback:
		return "give feedback with pear-" + string(choice.Phase)
	case pipeline.ChoiceVerify:
		return "verify again"
	case pipeline.ChoiceSkip:
		return "skip verification"
	case pipeline.ChoicePR:
		return "open the pull request"
	case pipeline.ChoiceOpen:
		return "try again"
	default:
		return string(choice.Kind)
	}
}

// applyChoice does the choice of the user.
func (r *Runner) applyChoice(ctx context.Context, in *bufio.Reader, task artifact.Task, action pipeline.Action, choice pipeline.Choice) error {
	switch choice.Kind {
	case pipeline.ChoiceApprove:
		if action.Gate == pipeline.GatePRReview {
			return r.approvePR(task)
		}
		return r.approve(ctx, action)
	case pipeline.ChoiceFeedback:
		return r.giveFeedback(ctx, in, task, choice.Phase)
	case pipeline.ChoicePR:
		return r.preparePR(ctx, task)
	case pipeline.ChoiceOpen:
		return r.openPR(ctx, task)
	case pipeline.ChoiceVerify:
		return r.runVerifyChoice(ctx, verifyAgainPrompt(r.TaskID))
	case pipeline.ChoiceSkip:
		return r.runVerifyChoice(ctx, skipVerifyPrompt(r.TaskID))
	default:
		return fmt.Errorf("unknown choice %q", choice.Kind)
	}
}

// runVerifyChoice runs a headless verify for the choices verify again and skip.
func (r *Runner) runVerifyChoice(ctx context.Context, in promptInput) error {
	note := "verify again"
	if in.SkipVerify {
		note = "skip verification"
	}
	return r.runHeadless(ctx, artifact.PhaseVerify, prompt(in), note, "")
}

// approve writes the plan approval when the next action did not change.
func (r *Runner) approve(ctx context.Context, action pipeline.Action) error {
	// Read the state again, because it can change while the user thinks.
	_, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if status.Next != action {
		return nil
	}
	return artifact.SetReview(r.Dir, artifact.ReviewApproved)
}

// showGate writes the summary, the reason, the path and the view of the gate.
func (r *Runner) showGate(ctx context.Context, task artifact.Task, action pipeline.Action) (string, error) {
	var commits []gateview.Commit
	if action.Gate == pipeline.GateFinalReview {
		var err error
		commits, err = taskCommits(ctx, r.Root, task)
		if err != nil {
			return "", err
		}
	}
	view := gateview.Build(gateview.Input{
		Dir: r.Dir, Task: task, Action: action, Documents: task.Documents, Commits: commits,
	})
	r.UI.View(view)
	return view.Artifact, nil
}

// readLine reads one line from in. It returns io.EOF at the end of the input.
func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err == nil {
		return line, nil
	}
	if errors.Is(err, io.EOF) && line != "" {
		return line, nil
	}
	return "", err
}
