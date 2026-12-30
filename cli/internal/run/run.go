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
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// errStopped is returned when the task waits for the user.
var errStopped = errors.New("stopped: the task waits for you")

// errNotSent is returned when the user sends no feedback.
var errNotSent = errors.New("stopped: no feedback was sent")

// PhaseError is a failure of one phase session. It carries the phase, the
// cause, the log path and the last message so the runner can print it once.
type PhaseError struct {
	Phase       artifact.Phase
	Cause       error
	LogPath     string
	LastMessage string

	display *ui.Phase
	printed bool
}

func (e *PhaseError) Error() string {
	msg := e.Cause.Error()
	prefix := string(e.Phase) + ": "
	if strings.HasPrefix(msg, prefix) {
		return msg
	}
	return prefix + msg
}

func (e *PhaseError) Unwrap() error { return e.Cause }

// printPhaseError prints a PhaseError once.
func (r *Runner) printPhaseError(e *PhaseError) {
	if e.printed {
		return
	}
	e.printed = true
	if e.display != nil {
		e.display.Fail(e.Cause.Error(), existingLogPath(e.LogPath), e.LastMessage)
		return
	}
	r.UI.Failure(e.Cause.Error())
}

// showPhaseError prints a PhaseError in err and reports whether err is one.
func (r *Runner) showPhaseError(err error) bool {
	e, ok := errors.AsType[*PhaseError](err)
	if !ok {
		return false
	}
	r.printPhaseError(e)
	return true
}

// Runner runs the phases of one task and stops at each gate.
type Runner struct {
	Root       string // project root
	Dir        string // task folder
	TaskID     string
	Spec       string // absolute path of the task spec, or ""
	Config     config.Config
	In         io.Reader
	UI         *ui.Printer
	SkipVerify bool // skip the next run of verify
}

// Run runs the phases until the task is done or a gate needs the user.
// It prints the error it returns, except an error that Fail printed.
func (r *Runner) Run(ctx context.Context) error {
	return r.report(r.run(ctx))
}

// report prints the error of an operation, except an error that Fail printed.
// It joins the error with the first terminal write error, so neither is lost.
func (r *Runner) report(err error) error {
	if err == nil {
		err = r.UI.Err()
	}
	if err == nil {
		return nil
	}
	if r.showPhaseError(err) {
		return joinError(err, r.UI.Err())
	}
	if errors.Is(err, errStopped) || errors.Is(err, errNotSent) {
		r.UI.Stopped(err.Error())
		return joinError(err, r.UI.Err())
	}
	r.UI.Failure(err.Error())
	return joinError(err, r.UI.Err())
}

// joinError returns err and writeErr together. It does not repeat writeErr
// when err already carries it.
func joinError(err, writeErr error) error {
	if writeErr == nil {
		return err
	}
	if err == nil {
		return writeErr
	}
	if errors.Is(err, writeErr) {
		return err
	}
	return errors.Join(err, writeErr)
}

// run runs the phases until the task is done or a gate needs the user.
// It returns nil only when the next action is ActionDone.
func (r *Runner) run(ctx context.Context) error {
	if err := r.checkSkills(ctx); err != nil {
		return err
	}
	in := bufio.NewReader(r.In)
	skipVerify := r.SkipVerify
	for {
		task, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
		if err != nil {
			return err
		}
		done, err := r.step(ctx, in, task, status, &skipVerify)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

// step does the next action of the task. It reports whether the task is done.
func (r *Runner) step(ctx context.Context, in *bufio.Reader, task artifact.Task, status pipeline.Status, skipVerify *bool) (bool, error) {
	switch status.Next.Kind {
	case pipeline.ActionDone:
		return true, nil
	case pipeline.ActionAsk:
		return false, r.gate(ctx, in, task, status.Next)
	case pipeline.ActionOpen:
		return false, r.openPR(ctx, task)
	case pipeline.ActionRun:
		return false, r.runAction(ctx, task, status, skipVerify)
	default:
		return false, fmt.Errorf("unknown action kind %q", status.Next.Kind)
	}
}

// runAction runs the next phase, or the skip-verify run in its place.
func (r *Runner) runAction(ctx context.Context, task artifact.Task, status pipeline.Status, skipVerify *bool) error {
	action := status.Next
	if *skipVerify && action.Phase == artifact.PhaseVerify {
		*skipVerify = false
		return r.runVerifyChoice(ctx, skipVerifyPrompt(r.TaskID))
	}
	r.showSpecChange(task, status)
	return r.runPhase(ctx, task, action)
}

// showSpecChange tells the user that the task spec changed and names the phases with results.
func (r *Runner) showSpecChange(task artifact.Task, status pipeline.Status) {
	if !task.SpecChanged || task.Ingest == nil {
		return
	}
	names := make([]string, 0, len(status.Phases))
	for _, phase := range status.Phases {
		if phase.Version > 0 {
			names = append(names, string(phase.Phase))
		}
	}
	r.UI.Info(
		"The task spec changed. Ingest is out of date.",
		"Phases with results: "+strings.Join(names, ", "),
	)
}

// checkSkills stops when pi does not list all six skills.
func (r *Runner) checkSkills(ctx context.Context) error {
	skills, err := pi.Skills(ctx, r.Root)
	if err != nil {
		return err
	}
	for _, phase := range artifact.Phases() {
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
	note := ""
	if action.Retry {
		note = "retry after NO_GO"
		r.UI.View(gateview.Retry(task.Documents))
	}
	in, err := r.promptInput(ctx, task, action)
	if err != nil {
		return err
	}
	return r.runHeadless(ctx, phase, prompt(in), note, "")
}

// sessionResult is what one pi session produced.
type sessionResult struct {
	text    string
	logPath string
	display *ui.Phase
	err     error
}

// runSession starts the display, runs pi, stops the display and protects pr.md.
func (r *Runner) runSession(ctx context.Context, phase artifact.Phase, sessionID, promptText, note, logPrefix, approved string) sessionResult {
	prBefore, err := readArtifact(r.Dir, artifact.PhasePR)
	if err != nil {
		return sessionResult{err: err}
	}
	logPath := r.logPath(logPrefix)
	ph := r.UI.StartPhase(string(phase), r.Config.Model(phase), note)
	text, runErr := pi.Run(ctx, pi.Session{
		Dir:       r.Root,
		Model:     r.Config.Model(phase),
		SessionID: sessionID,
		Prompt:    promptText,
		LogPath:   logPath,
		Activity:  ph.Activity,
	})
	ph.Stop()
	rejected, rejectErr := artifact.RejectPR(r.Dir, prBefore, approved)
	if rejectErr != nil {
		return sessionResult{text: text, logPath: logPath, display: ph, err: rejectErr}
	}
	if rejected {
		r.UI.Info(prApprovalRejectedMessage)
	}
	return sessionResult{text: text, logPath: logPath, display: ph, err: runErr}
}

// runHeadless runs one phase in a new headless pi session and checks its result.
func (r *Runner) runHeadless(ctx context.Context, phase artifact.Phase, promptText, note, approved string) error {
	if err := r.UI.Err(); err != nil {
		return err
	}
	before, err := readArtifact(r.Dir, phase)
	if err != nil {
		return err
	}
	logName := string(phase)
	if approved != "" {
		logName = "open-pr"
	}
	result := r.runSession(ctx, phase, "", promptText, note, logName, approved)
	if result.err != nil && result.display == nil {
		return result.err
	}
	if result.err != nil {
		return &PhaseError{
			Phase: phase, Cause: result.err, LogPath: result.logPath,
			LastMessage: result.text, display: result.display,
		}
	}
	if err := r.checkResult(ctx, phase, before, approved); err != nil {
		return &PhaseError{
			Phase: phase, Cause: err, LogPath: result.logPath,
			LastMessage: result.text, display: result.display,
		}
	}
	result.display.Done(result.text)
	return nil
}

// checkResult checks that the phase changed its artifact and that the next
// action is not the same phase.
func (r *Runner) checkResult(ctx context.Context, phase artifact.Phase, before []byte, approved string) error {
	after, err := readArtifact(r.Dir, phase)
	if err != nil {
		return err
	}
	// An unchanged artifact would make the loop run this phase again, forever.
	if bytes.Equal(before, after) {
		return fmt.Errorf("%s: pi did not change %s.md", phase, phase)
	}
	_, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if status.Next.Kind == pipeline.ActionRun && status.Next.Phase == phase {
		return fmt.Errorf("%s: the next action is still a run of pear-%s", phase, phase)
	}
	if phase == artifact.PhasePR && approved == "" {
		if status.Next.Kind != pipeline.ActionAsk || status.Next.Gate != pipeline.GatePRReview {
			return fmt.Errorf("pr: the next action is not the pr review gate: %s", status.Next.Reason)
		}
	}
	if phase == artifact.PhasePR && approved != "" && status.Next.Kind != pipeline.ActionDone {
		return fmt.Errorf("pr: the next action is not done: %s", status.Next.Reason)
	}
	return nil
}

// existingLogPath returns path when the log file exists, otherwise empty.
func existingLogPath(path string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// promptInput builds the input of the prompt for a headless phase.
func (r *Runner) promptInput(ctx context.Context, task artifact.Task, action pipeline.Action) (promptInput, error) {
	in := phasePrompt(r.TaskID, action.Phase, r.Spec, action.Retry)
	if err := r.addUserCommits(ctx, task, &in); err != nil {
		return promptInput{}, err
	}
	return in, nil
}

// addUserCommits sets UserCommits for the plan and implement phases when the
// branch contains commits that are not agent commits.
func (r *Runner) addUserCommits(ctx context.Context, task artifact.Task, in *promptInput) error {
	if in.Phase != artifact.PhasePlan && in.Phase != artifact.PhaseImplement {
		return nil
	}
	commits, err := taskCommits(ctx, r.Root, task)
	if err != nil {
		return err
	}
	in.UserCommits = hasUserCommit(commits)
	return nil
}

// hasUserCommit reports whether one of the commits is from the user.
func hasUserCommit(commits []gateview.Commit) bool {
	for _, c := range commits {
		if c.Author == gateview.AuthorYou {
			return true
		}
	}
	return false
}

// hasUnverifiedCommit reports whether one of the commits is not verified.
func hasUnverifiedCommit(commits []gateview.Commit) bool {
	for _, c := range commits {
		if !c.Verified {
			return true
		}
	}
	return false
}

// readArtifact reads the bytes of the artifact of a phase. A missing file gives nil.
func readArtifact(dir string, phase artifact.Phase) ([]byte, error) {
	path := filepath.Join(dir, phase.File())
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

// logPath returns the path of the event log with the given name prefix.
func (r *Runner) logPath(prefix string) string {
	name := fmt.Sprintf("%s-%s.jsonl", prefix, time.Now().UTC().Format("20060102T150405.000Z"))
	return filepath.Join(r.Dir, "logs", name)
}
