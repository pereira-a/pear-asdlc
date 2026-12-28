package run

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// Runner runs the phases of one task and stops at each gate.
type Runner struct {
	Root   string // project root
	Dir    string // task folder
	TaskID string
	Spec   string // absolute path of the task spec, or ""
	Config config.Config
	In     io.Reader
	Out    io.Writer
	Err    io.Writer
}

// Run runs the phases until the task is done or a gate needs the user.
// It returns nil only when the next action is ActionDone.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.checkSkills(ctx); err != nil {
		return err
	}
	in := bufio.NewReader(r.In)
	for {
		task, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
		if err != nil {
			return err
		}
		switch status.Next.Kind {
		case pipeline.ActionDone:
			return nil
		case pipeline.ActionAsk:
			if err := r.gate(ctx, in, task, status.Next); err != nil {
				return err
			}
		case pipeline.ActionRun:
			if err := r.runPhase(ctx, task, status.Next); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown action kind %q", status.Next.Kind)
		}
	}
}

// checkSkills stops when pi does not list all six skills.
func (r *Runner) checkSkills(ctx context.Context) error {
	skills, err := pi.Skills(ctx, r.Root)
	if err != nil {
		return err
	}
	for _, phase := range []artifact.Phase{
		artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan,
		artifact.PhaseImplement, artifact.PhaseVerify, artifact.PhasePR,
	} {
		name := "pear-" + string(phase)
		if !slices.Contains(skills, name) {
			return fmt.Errorf("pi does not list the skill %s", name)
		}
	}
	return nil
}

// runPhase runs one phase in a new headless pi session.
func (r *Runner) runPhase(ctx context.Context, task artifact.Task, action pipeline.Action) error {
	phase := action.Phase
	fmt.Fprintf(r.Err, "%s: %s\n", phase, action.Summary)
	if action.Retry {
		data, err := os.ReadFile(filepath.Join(r.Dir, "verify.md"))
		if err != nil {
			return fmt.Errorf("read verify.md: %w", err)
		}
		fmt.Fprintln(r.Out, artifact.Section(data, "Findings"))
	}
	before, err := readArtifact(r.Dir, phase)
	if err != nil {
		return err
	}
	text, err := pi.Run(ctx, pi.Session{
		Dir:     r.Root,
		Model:   r.Config.Model(phase),
		Prompt:  prompt(r.promptInput(action)),
		LogPath: r.logPath(phase),
	})
	if err != nil {
		return fmt.Errorf("%s: %w", phase, err)
	}
	after, err := readArtifact(r.Dir, phase)
	if err != nil {
		return err
	}
	if bytes.Equal(before, after) {
		return fmt.Errorf("%s: pi did not change %s.md. Last message: %s", phase, phase, strings.TrimSpace(text))
	}
	_, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if status.Next.Kind == pipeline.ActionRun && status.Next.Phase == phase {
		return fmt.Errorf("%s: the next action is still a run of pear-%s. Last message: %s",
			phase, phase, strings.TrimSpace(text))
	}
	fmt.Fprintf(r.Err, "%s: done\n", phase)
	return nil
}

// promptInput builds the input of the prompt for a headless phase.
func (r *Runner) promptInput(action pipeline.Action) promptInput {
	in := promptInput{
		TaskID:   r.TaskID,
		Phase:    action.Phase,
		Headless: true,
		Retry:    action.Retry,
	}
	if action.Phase == artifact.PhaseIngest {
		in.SpecPath = r.Spec
	}
	return in
}

// readArtifact reads the bytes of the artifact of a phase. A missing file gives nil.
func readArtifact(dir string, phase artifact.Phase) ([]byte, error) {
	path := filepath.Join(dir, string(phase)+".md")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

// logPath returns the path of the event log of a phase.
func (r *Runner) logPath(phase artifact.Phase) string {
	name := fmt.Sprintf("%s-%s.jsonl", phase, time.Now().UTC().Format("20060102T150405Z"))
	return filepath.Join(r.Dir, "logs", name)
}
