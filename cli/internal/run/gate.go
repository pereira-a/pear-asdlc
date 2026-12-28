package run

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// gate shows a gate, reads the choice of the user and does the choice.
func (r *Runner) gate(ctx context.Context, in *bufio.Reader, task artifact.Task, action pipeline.Action) error {
	if err := r.showGate(ctx, task, action); err != nil {
		return err
	}
	choices := action.Choices()
	for {
		lines := make([]string, 0, len(choices)+1)
		for i, choice := range choices {
			lines = append(lines, fmt.Sprintf("  %d) %s", i+1, choiceLabel(choice)))
		}
		lines = append(lines, "  q) quit")
		if _, err := fmt.Fprintln(r.Out, strings.Join(lines, "\n")); err != nil {
			return err
		}
		line, err := readLine(in)
		if err != nil {
			return errors.New("stopped: the task waits for you")
		}
		text := strings.TrimSpace(line)
		if text == "q" {
			return errors.New("stopped: the task waits for you")
		}
		n, convErr := strconv.Atoi(text)
		if convErr != nil || n < 1 || n > len(choices) {
			continue
		}
		return r.applyChoice(ctx, task, action, choices[n-1])
	}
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
	default:
		return string(choice.Kind)
	}
}

// applyChoice does the choice of the user.
func (r *Runner) applyChoice(ctx context.Context, task artifact.Task, action pipeline.Action, choice pipeline.Choice) error {
	switch choice.Kind {
	case pipeline.ChoiceApprove:
		return r.approve(ctx, action)
	case pipeline.ChoiceFeedback:
		return r.openFeedback(ctx, task, choice.Phase)
	case pipeline.ChoicePR:
		return r.openPR(ctx, task)
	case pipeline.ChoiceVerify:
		return r.runVerifyChoice(ctx, promptInput{
			TaskID: r.TaskID, Phase: artifact.PhaseVerify, Headless: true, VerifyAgain: true,
		})
	case pipeline.ChoiceSkip:
		return r.runVerifyChoice(ctx, promptInput{
			TaskID: r.TaskID, Phase: artifact.PhaseVerify, Headless: true, SkipVerify: true,
		})
	default:
		return fmt.Errorf("unknown choice %q", choice.Kind)
	}
}

// openFeedback opens an interactive session for a phase with user feedback.
func (r *Runner) openFeedback(ctx context.Context, task artifact.Task, phase artifact.Phase) error {
	in, err := r.feedbackInput(ctx, task, phase)
	if err != nil {
		return err
	}
	if err := pi.Open(ctx, pi.Session{Dir: r.Root, Model: r.Config.Model(phase), Prompt: prompt(in)}); err != nil {
		return fmt.Errorf("%s: %w", phase, err)
	}
	return nil
}

// openPR opens an interactive session for the pr phase.
func (r *Runner) openPR(ctx context.Context, task artifact.Task) error {
	in := promptInput{TaskID: r.TaskID, Phase: artifact.PhasePR, PR: true}
	if task.Verify != nil && task.Verify.Verdict == artifact.VerdictGo {
		commits, err := taskCommits(ctx, r.Root, task)
		if err != nil {
			return err
		}
		in.Unverified = hasUnverifiedCommit(commits)
	}
	if err := pi.Open(ctx, pi.Session{
		Dir: r.Root, Model: r.Config.Model(artifact.PhasePR), Prompt: prompt(in),
	}); err != nil {
		return fmt.Errorf("pr: %w", err)
	}
	return nil
}

// runVerifyChoice runs a headless verify for the choices verify again and skip.
func (r *Runner) runVerifyChoice(ctx context.Context, in promptInput) error {
	line := "verify: verify again"
	if in.SkipVerify {
		line = "verify: skip verification"
	}
	if _, err := fmt.Fprintln(r.Err, line); err != nil {
		return err
	}
	if err := r.runHeadless(ctx, artifact.PhaseVerify, prompt(in)); err != nil {
		return err
	}
	_, err := fmt.Fprintln(r.Err, "verify: done")
	return err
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

// gateSection is one section of an artifact that a gate shows.
type gateSection struct {
	file    string
	heading string
}

// showGate writes the summary, the reason, the path and the sections of the gate.
func (r *Runner) showGate(ctx context.Context, task artifact.Task, action pipeline.Action) error {
	lines := []string{
		action.Summary,
		"Reason: " + action.Reason,
		"Artifact: " + filepath.Join(r.Dir, string(action.Phase)+".md"),
	}
	for _, s := range gateSections(action.Gate, action.Phase) {
		data, err := os.ReadFile(filepath.Join(r.Dir, s.file))
		if err != nil {
			continue
		}
		if section := artifact.Section(data, s.heading); section != "" {
			lines = append(lines, "", "## "+s.heading, "", section)
		}
	}
	if action.Gate == pipeline.GateFinalReview {
		more, err := r.commitLines(ctx, task)
		if err != nil {
			return err
		}
		lines = append(lines, more...)
	}
	_, err := fmt.Fprintln(r.Out, strings.Join(lines, "\n"))
	return err
}

// gateSections returns the sections of artifacts that a gate shows.
func gateSections(gate pipeline.GateKind, phase artifact.Phase) []gateSection {
	switch gate {
	case pipeline.GateQuestions:
		return []gateSection{
			{file: string(phase) + ".md", heading: "Open questions"},
			{file: "research.md", heading: "Assumptions check"},
		}
	case pipeline.GatePlanReview:
		return []gateSection{
			{file: "plan.md", heading: "Summary"},
			{file: "plan.md", heading: "Approach"},
			{file: "plan.md", heading: "Decisions for review"},
		}
	case pipeline.GateFailed:
		return []gateSection{
			{file: "implement.md", heading: "Summary"},
			{file: "implement.md", heading: "Gate"},
			{file: "implement.md", heading: "Deviations"},
		}
	case pipeline.GateNoGo, pipeline.GateRepeatedNoGo:
		return []gateSection{{file: "verify.md", heading: "Findings"}}
	case pipeline.GateFinalReview:
		return []gateSection{
			{file: "verify.md", heading: "Summary"},
			{file: "verify.md", heading: "Findings"},
		}
	default:
		return nil
	}
}

// commitLines returns the lines of the branch, the diff command and the task commits.
func (r *Runner) commitLines(ctx context.Context, task artifact.Task) ([]string, error) {
	if task.Implement == nil {
		return nil, nil
	}
	commits, err := taskCommits(ctx, r.Root, task)
	if err != nil {
		return nil, err
	}
	lines := []string{
		"",
		"Branch: " + task.Implement.Branch,
		"Diff: git diff " + task.Implement.BaseCommit + ".." + task.Implement.Branch,
	}
	for _, c := range commits {
		state := "not verified"
		if c.Verified {
			state = "verified"
		}
		lines = append(lines, fmt.Sprintf("  %s %-7s %s %s", shortHash(c.Hash), c.Author, state, c.Subject))
	}
	return lines, nil
}

// shortHash returns the first 7 characters of a hash.
func shortHash(hash string) string {
	if len(hash) < 7 {
		return hash
	}
	return hash[:7]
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
