package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// PhaseError is a failure of one phase session. It carries the phase, the
// cause, the log path and the last message so the runner can print it once.
type PhaseError struct {
	Phase       artifact.Phase
	Cause       error
	LogPath     string
	LastMessage string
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

// failPhase reports the failure of a phase and returns it.
func (r *Runner) failPhase(phase artifact.Phase, result sessionResult, cause error) error {
	err := &PhaseError{
		Phase: phase, Cause: cause,
		LogPath: existingLogPath(result.logPath), LastMessage: result.text,
	}
	r.Progress.PhaseFailed(err)
	return err
}

// Runner runs the phases of one task and stops at each gate.
type Runner struct {
	Root       string // project root
	Dir        string // task folder
	TaskID     string
	Spec       string // absolute path of the task spec, or ""
	Config     config.Config
	Progress   Progress
	SkipVerify bool // skip the next run of verify

	skillsChecked bool
	lock          *runstate.Lock
	record        *activeRun
	worktreeDir   string
	worktreeReady bool
	trustNoticed  bool
}

// Run runs the phases until a gate, a failure or the end of the task.
// It returns nil and no error when the task is done.
func (r *Runner) Run(ctx context.Context) (*Gate, error) {
	var gate *Gate
	err := r.work(ctx, func(ctx context.Context) error {
		var err error
		gate, err = r.run(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return gate, nil
}

// run runs the phases while the caller holds the lock.
func (r *Runner) run(ctx context.Context) (*Gate, error) {
	if err := r.CheckSkills(ctx); err != nil {
		return nil, err
	}
	for {
		task, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
		if err != nil {
			return nil, err
		}
		switch status.Next.Kind {
		case pipeline.ActionDone:
			return nil, nil
		case pipeline.ActionAsk:
			return r.newGate(ctx, task, status.Next)
		case pipeline.ActionOpen:
			err = r.openPR(ctx, task)
		case pipeline.ActionRun:
			err = r.runAction(ctx, task, status)
		default:
			err = fmt.Errorf("unknown action kind %q", status.Next.Kind)
		}
		if err != nil {
			return nil, err
		}
	}
}

// runAction runs the next phase, or the skip-verify run in its place.
func (r *Runner) runAction(ctx context.Context, task artifact.Task, status pipeline.Status) error {
	action := status.Next
	if r.SkipVerify && action.Phase == artifact.PhaseVerify {
		r.SkipVerify = false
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
	r.Progress.Notice(
		"The task spec changed. Ingest is out of date.",
		"Phases with results: "+strings.Join(names, ", "),
	)
}

// CheckSkills stops when pi does not list all six skills.
// A successful check is remembered for the life of the runner.
func (r *Runner) CheckSkills(ctx context.Context) error {
	if r.skillsChecked {
		return nil
	}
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
	r.skillsChecked = true
	return nil
}

// runPhase runs one phase in a new headless pi session.
func (r *Runner) runPhase(ctx context.Context, task artifact.Task, action pipeline.Action) error {
	phase := action.Phase
	note := ""
	why := sessionWhy("")
	if action.Retry {
		note = "retry after NO_GO"
		why = whyRetry
		r.Progress.Retry(gateview.Retry(task.Documents))
	}
	in, err := r.promptInput(ctx, task, action)
	if err != nil {
		return err
	}
	return r.runHeadless(ctx, phase, prompt(in), note, "", why)
}

// sessionResult is what one pi session produced.
type sessionResult struct {
	text    string
	logPath string
	started bool
	active  *activeSession
	err     error
}

// runSession starts the display, runs pi, stops the display and protects pr.md.
func (r *Runner) runSession(ctx context.Context, phase artifact.Phase, sessionID, promptText, note, logPrefix, approved, feedback string, why sessionWhy) sessionResult {
	folder, err := r.sessionFolder(ctx)
	if err != nil {
		return sessionResult{err: err}
	}
	prBefore, err := readArtifact(r.Dir, artifact.PhasePR)
	if err != nil {
		return sessionResult{err: err}
	}
	started := time.Now().UTC()
	logPath := r.logPath(logPrefix, started)
	if err := r.startSessionRecord(phase, logPath, started); err != nil {
		return sessionResult{err: err}
	}
	active, err := r.startSession(phase, logPath, started, why, feedback)
	if err != nil {
		return sessionResult{err: err}
	}
	active.folder = folder
	r.Progress.PhaseStarted(phase, r.Config.Model(phase), note)
	text, runErr := pi.Run(ctx, pi.Session{
		Dir:         folder,
		Model:       r.Config.Model(phase),
		SessionID:   sessionID,
		Prompt:      promptText,
		LogPath:     logPath,
		Activity:    r.Progress.Activity,
		LockFile:    r.lockFile(),
		Started:     r.agentStarted,
		SaveError:   active.recordSaveError,
		TrustFolder: r.Root,
		Notice:      r.trustNotice,
	})
	if _, ok := errors.AsType[*pi.LogError](runErr); ok {
		active.logOpenFailed = true
	}
	r.Progress.SessionEnded()
	rejected, rejectErr := artifact.RejectPR(r.Dir, prBefore, approved)
	if rejectErr != nil {
		return sessionResult{text: text, logPath: logPath, started: true, active: active, err: rejectErr}
	}
	if rejected {
		r.Progress.Notice(prApprovalRejectedMessage)
	}
	return sessionResult{text: text, logPath: logPath, started: true, active: active, err: runErr}
}

// runHeadless runs one phase in a new headless pi session and checks its result.
func (r *Runner) runHeadless(ctx context.Context, phase artifact.Phase, promptText, note, approved string, why sessionWhy) (err error) {
	if err := r.Progress.Err(); err != nil {
		return err
	}
	before, err := readArtifact(r.Dir, phase)
	if err != nil {
		return err
	}
	if why == "" || why == whyRetry {
		why = r.resolveWhy(phase, before != nil, why == whyRetry)
	}
	logName := string(phase)
	if approved != "" {
		logName = "open-pr"
	}
	result := r.runSession(ctx, phase, "", promptText, note, logName, approved, "", why)
	if result.err != nil && !result.started {
		return result.err
	}
	if result.active != nil {
		defer func() { r.finishSession(result.active, phase, ctx, err) }()
	}
	if result.err != nil {
		return r.failPhase(phase, result, result.err)
	}
	if err := r.checkResult(ctx, phase, before, approved); err != nil {
		return r.failPhase(phase, result, err)
	}
	r.Progress.PhaseFinished(phase, result.text)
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
	if action.Phase == artifact.PhaseImplement && task.Implement == nil {
		in.FirstImplement = true
		in.StartBranch = r.startBranchForPrompt(ctx)
	}
	if err := r.addUserCommits(ctx, task, &in); err != nil {
		return promptInput{}, err
	}
	return in, nil
}

// startBranchForPrompt returns the branch that the task started from for the
// first implement prompt. It does not change anything.
func (r *Runner) startBranchForPrompt(ctx context.Context) string {
	if branch, ok := r.recordedStartBranch(); ok {
		return branch
	}
	if r.worktreeFolderWithoutRecord() {
		return ""
	}
	branch, err := git.CurrentBranch(ctx, r.Root)
	if err != nil {
		return ""
	}
	return branch
}

// recordedStartBranch returns the recorded start branch when pear knows it.
func (r *Runner) recordedStartBranch() (string, bool) {
	info, ok, err := worktree.Read(r.Dir)
	if err != nil || !ok {
		return "", false
	}
	if !info.ReadyAt.IsZero() || taskHasSessions(r.Dir) {
		return info.StartBranch, true
	}
	return "", false
}

// worktreeFolderWithoutRecord reports an existing worktree folder without a
// worktree.json file, whose start branch pear does not know.
func (r *Runner) worktreeFolderWithoutRecord() bool {
	if _, ok, err := worktree.Read(r.Dir); err != nil || ok {
		return false
	}
	target, err := worktree.Dir(r.Root, r.TaskID)
	if err != nil {
		return false
	}
	stat, err := os.Lstat(target)
	return err == nil && stat.IsDir()
}

// taskHasSessions reports whether the task has at least one session file.
func taskHasSessions(dir string) bool {
	paths, err := runstate.SessionFiles(dir)
	return err == nil && len(paths) > 0
}

// sessionFolder returns the worktree folder of the task, making it when needed.
func (r *Runner) sessionFolder(ctx context.Context) (string, error) {
	if r.worktreeReady {
		return r.worktreeDir, nil
	}
	branch := ""
	if task := artifact.LoadPartial(r.Dir); task.Implement != nil {
		branch = task.Implement.Branch
	}
	folder, err := worktree.Ensure(ctx, worktree.Options{
		Root:     r.Root,
		Dir:      r.Dir,
		TaskID:   r.TaskID,
		Branch:   branch,
		Worktree: r.Config.Worktree,
		Notice:   r.notice,
		LockFile: r.lockFile(),
	})
	if err != nil {
		return "", r.prepareError(ctx, err)
	}
	if folder == r.Root {
		r.notice("The project has no commit yet, so the agents work in your checkout.")
	}
	r.worktreeDir = folder
	r.worktreeReady = true
	return folder, nil
}

// retryError adds how to try a failed preparation again.
type retryError struct {
	err    error
	taskID string
}

func (e *retryError) Error() string {
	return e.err.Error() + " Run pear run " + e.taskID + " <spec> to try again."
}

func (e *retryError) Unwrap() error { return e.err }

// prepareError adds how to try a failed preparation again. It adds nothing
// when the user stopped the run or the message already names pear run.
func (r *Runner) prepareError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	if _, ok := errors.AsType[*worktree.RunHintError](err); ok {
		return err
	}
	retry := "Run pear run " + r.TaskID + " <spec> to try again."
	if setupErr, ok := errors.AsType[*worktree.SetupError](err); ok {
		return setupErr.WithHint(retry)
	}
	return &retryError{err: err, taskID: r.TaskID}
}

// notice sends lines of pear text when a progress receiver is set.
func (r *Runner) notice(lines ...string) {
	if r.Progress != nil {
		r.Progress.Notice(lines...)
	}
}

// trustNotice shows the trust file problem once per pear start.
func (r *Runner) trustNotice(text string) {
	if r.trustNoticed {
		return
	}
	r.trustNoticed = true
	r.notice(text)
}

// addUserCommits sets UserCommits for the plan and implement phases when the
// branch contains commits that are not agent commits.
func (r *Runner) addUserCommits(ctx context.Context, task artifact.Task, in *promptInput) error {
	if in.Phase != artifact.PhasePlan && in.Phase != artifact.PhaseImplement {
		return nil
	}
	commits, err := TaskCommits(ctx, r.Root, task)
	if err != nil {
		return err
	}
	in.UserCommits = slices.ContainsFunc(commits, func(c gateview.Commit) bool {
		return c.Author == gateview.AuthorYou
	})
	return nil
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
func (r *Runner) logPath(prefix string, started time.Time) string {
	name := fmt.Sprintf("%s-%s.jsonl", prefix, started.Format("20060102T150405.000Z"))
	return filepath.Join(r.Dir, "logs", name)
}
