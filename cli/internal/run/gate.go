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
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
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
		lines := make([]string, 0, len(choices)+2)
		for i, choice := range choices {
			lines = append(lines, fmt.Sprintf("%d) %s", i+1, choiceLabel(choice)))
		}
		if artifactPath != "" {
			lines = append(lines, "o) open "+filepath.Base(artifactPath)+" in your editor")
		}
		lines = append(lines, "q) quit")
		if err := r.UI.Info(lines...); err != nil {
			return err
		}
		line, err := readLine(in)
		if err != nil {
			return errStopped
		}
		text := strings.TrimSpace(line)
		if text == "q" {
			return errStopped
		}
		if text == "o" && artifactPath != "" {
			if err := editor.Open(ctx, artifactPath); err != nil {
				if failErr := r.UI.Failure(err.Error()); failErr != nil {
					return failErr
				}
			}
			return nil
		}
		n, convErr := strconv.Atoi(text)
		if convErr != nil || n < 1 || n > len(choices) {
			continue
		}
		return r.applyChoice(ctx, in, task, action, choices[n-1])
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
func (r *Runner) applyChoice(ctx context.Context, in *bufio.Reader, task artifact.Task, action pipeline.Action, choice pipeline.Choice) error {
	switch choice.Kind {
	case pipeline.ChoiceApprove:
		return r.approve(ctx, action)
	case pipeline.ChoiceFeedback:
		_, err := r.giveFeedback(ctx, in, task, choice.Phase)
		return err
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
	note := "verify again"
	if in.SkipVerify {
		note = "skip verification"
	}
	return r.runHeadless(ctx, artifact.PhaseVerify, prompt(in), note)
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

// showGate writes the summary, the reason, the path and the view of the gate.
func (r *Runner) showGate(ctx context.Context, task artifact.Task, action pipeline.Action) (string, error) {
	docs, err := artifact.ReadDocuments(r.Dir)
	if err != nil {
		return "", err
	}
	var commits []gateview.Commit
	if action.Gate == pipeline.GateFinalReview {
		list, err := taskCommits(ctx, r.Root, task)
		if err != nil {
			return "", err
		}
		for _, c := range list {
			commits = append(commits, gateview.Commit{
				Hash: c.Hash, Subject: c.Subject, Author: c.Author, Verified: c.Verified,
			})
		}
	}
	view := gateview.Build(gateview.Input{
		Dir: r.Dir, Task: task, Action: action, Documents: docs, Commits: commits,
	})
	if err := r.UI.View(view); err != nil {
		return "", err
	}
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
