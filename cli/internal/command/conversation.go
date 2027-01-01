package command

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/editor"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// errStopped is returned when the task waits for the user.
var errStopped = errors.New("stopped: the task waits for you")

// errNotSent is returned when the user sends no feedback.
var errNotSent = errors.New("stopped: no feedback was sent")

// conversation is the dialog with the user about one task.
type conversation struct {
	app    *app.App
	ui     *ui.Printer
	in     *bufio.Reader // the only reader of the input
	source io.Reader     // the input itself, for the terminal input area
}

// newConversation returns the conversation about the task of runner.
func newConversation(runner *run.Runner, printer *ui.Printer, in io.Reader) *conversation {
	runner.Progress = &progress{ui: printer}
	return &conversation{app: app.New(runner), ui: printer, in: bufio.NewReader(in), source: in}
}

// run runs the task and asks the user at each gate.
func (c *conversation) run(ctx context.Context) error {
	return c.report(c.runUntilDone(ctx))
}

// runUntilDone runs the task until it is done, a gate needs the user or a phase fails.
func (c *conversation) runUntilDone(ctx context.Context) error {
	for {
		gate, err := c.app.Run(ctx)
		if err != nil || gate == nil {
			return err
		}
		if err := c.askGate(ctx, gate); err != nil {
			return err
		}
	}
}

// report prints the error of an operation, except an error that progress printed.
// It joins the error with the first terminal write error, so neither is lost.
func (c *conversation) report(err error) error {
	if err == nil {
		err = c.ui.Err()
	}
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*run.PhaseError](err); ok {
		return joinError(err, c.ui.Err())
	}
	if errors.Is(err, errStopped) || errors.Is(err, errNotSent) {
		c.ui.Stopped(err.Error())
		return joinError(err, c.ui.Err())
	}
	c.ui.Failure(err.Error())
	return joinError(err, c.ui.Err())
}

// joinError returns err and writeErr together. It does not repeat writeErr
// when err already carries it.
func joinError(err, writeErr error) error {
	if writeErr == nil || errors.Is(err, writeErr) {
		return err
	}
	return errors.Join(err, writeErr)
}

// askGate shows a gate, reads the choice of the user and does the choice.
func (c *conversation) askGate(ctx context.Context, gate *run.Gate) error {
	c.ui.View(gate.View)
	artifactPath := gate.View.Artifact
	choices := gate.Action.Choices()
	for {
		c.ui.Info(gateLines(choices, artifactPath)...)
		if err := c.ui.Err(); err != nil {
			return err
		}
		text, err := gateText(c.in)
		if err != nil {
			return err
		}
		if text == "q" {
			return errStopped
		}
		if text == "o" && artifactPath != "" {
			if err := editor.Open(ctx, artifactPath); err != nil {
				c.ui.Failure(err.Error())
			}
			return nil
		}
		if choice, ok := parseChoice(text, choices); ok {
			return c.applyChoice(ctx, gate, choice)
		}
	}
}

// applyChoice does the choice of the user.
func (c *conversation) applyChoice(ctx context.Context, gate *run.Gate, choice pipeline.Choice) error {
	if choice.Kind == pipeline.ChoiceFeedback {
		return c.giveFeedback(ctx, gate.Task, choice.Phase)
	}
	return c.app.Apply(ctx, gate, choice)
}

// giveFeedback reads feedback text, sends it and offers to send it again on a failure.
func (c *conversation) giveFeedback(ctx context.Context, task artifact.Task, phase artifact.Phase) error {
	text, sent, err := c.readFeedback(phase)
	if err != nil {
		return err
	}
	if !sent {
		return nil
	}
	for {
		err := c.app.SendFeedback(ctx, task, phase, text)
		if err == nil {
			return nil
		}
		if _, ok := errors.AsType[*run.PhaseError](err); !ok {
			c.ui.Failure(err.Error())
		}
	choices:
		for {
			c.ui.Info(
				"1) send the same text again",
				"2) go back without this text",
				"q) quit",
			)
			if writeErr := c.ui.Err(); writeErr != nil {
				return joinError(err, writeErr)
			}
			line, readErr := readLine(c.in)
			if readErr != nil {
				return errStopped
			}
			switch strings.TrimSpace(line) {
			case "1":
				break choices
			case "2":
				return nil
			case "q":
				return errStopped
			}
		}
	}
}

// feedback prepares feedback to one phase, reads or checks the text, sends it and reports the error.
func (c *conversation) feedback(ctx context.Context, phase artifact.Phase, text string, ask bool) error {
	task, err := c.app.PrepareFeedback(ctx, phase)
	if err != nil {
		return err
	}
	var sent bool
	if ask {
		text, sent, err = c.readFeedback(phase)
	} else {
		text, sent, err = c.checkFeedback(text, nil)
	}
	if err != nil {
		return err
	}
	if !sent {
		return errNotSent
	}
	return c.app.SendFeedback(ctx, task, phase, text)
}

// readFeedback reads the feedback text of the user.
func (c *conversation) readFeedback(phase artifact.Phase) (string, bool, error) {
	c.ui.Info(fmt.Sprintf("Write your feedback for pear-%s.", phase))
	if err := c.ui.Err(); err != nil {
		return "", false, err
	}
	text, err := c.ui.ReadText(c.in, c.source)
	return c.checkFeedback(text, err)
}

// checkFeedback checks the result of the input.
func (c *conversation) checkFeedback(text string, err error) (string, bool, error) {
	switch {
	case errors.Is(err, ui.ErrCancelled):
		return "", false, nil
	case errors.Is(err, ui.ErrInterrupted):
		return "", false, errStopped
	case err != nil:
		return "", false, err
	}
	if strings.TrimSpace(text) == "" {
		c.ui.Info("The feedback is empty. Nothing was sent.")
		return "", false, nil
	}
	return text, true, nil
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
