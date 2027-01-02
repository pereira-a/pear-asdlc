package run

import (
	"cmp"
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
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

// sessionWhy says why an agent session started.
type sessionWhy string

// The known reasons of a session.
const (
	whyOpenPR      sessionWhy = "open_pr"
	whyFeedback    sessionWhy = "feedback"
	whySkipVerify  sessionWhy = "skip_verify"
	whyVerifyAgain sessionWhy = "verify_again"
	whyRetry       sessionWhy = "retry"
	whyResumed     sessionWhy = "resumed"
	whyFirstRun    sessionWhy = "first_run"
	whyInputChange sessionWhy = "input_changed"
)

// activeSession is a session file that was started and not completed yet.
type activeSession struct {
	path          string
	record        runstate.Session
	saveError     error
	logOpenFailed bool
}

// recordSaveError keeps the first error from saving a file of the session.
func (a *activeSession) recordSaveError(err error) {
	if err != nil && a.saveError == nil {
		a.saveError = err
	}
}

// resolveWhy picks the automatic reason for a normal run of phase.
func (r *Runner) resolveWhy(phase artifact.Phase, hasArtifact, retry bool) sessionWhy {
	if retry {
		return automaticWhy(phase, hasArtifact, true, nil)
	}
	sessions, err := runstate.Sessions(r.Dir)
	if err != nil {
		sessions = nil
	}
	return automaticWhy(phase, hasArtifact, false, sessions)
}

// automaticWhy returns the reason after the explicit ones: retry, then resumed,
// first run and changed input.
func automaticWhy(phase artifact.Phase, hasArtifact, retry bool, sessions []runstate.Session) sessionWhy {
	if retry {
		return whyRetry
	}
	if last, ok := lastPhaseSession(phase, sessions); ok && last.Result != runstate.SessionFinished {
		return whyResumed
	}
	if !hasArtifact {
		return whyFirstRun
	}
	return whyInputChange
}

// lastPhaseSession returns the newest session of phase.
func lastPhaseSession(phase artifact.Phase, sessions []runstate.Session) (runstate.Session, bool) {
	var last runstate.Session
	found := false
	for _, session := range sessions {
		if session.Phase != string(phase) {
			continue
		}
		if !found || session.StartedAt.After(last.StartedAt) {
			last = session
			found = true
		}
	}
	return last, found
}

// startSession writes the start of the session file before pi starts.
func (r *Runner) startSession(phase artifact.Phase, logPath string, started time.Time, why sessionWhy, feedback string) (*activeSession, error) {
	fingerprints, err := artifactFingerprints(r.Dir)
	if err != nil {
		return nil, err
	}
	record := runstate.Session{
		Phase:        string(phase),
		Why:          string(why),
		Model:        r.Config.Model(phase),
		StartedAt:    started,
		Feedback:     feedback,
		Fingerprints: fingerprints,
	}
	path := runstate.SessionPath(logPath)
	active := &activeSession{path: path, record: record}
	active.recordSaveError(runstate.WriteSession(path, record))
	return active, nil
}

// finishSession completes the session file on every way out.
func (r *Runner) finishSession(active *activeSession, phase artifact.Phase, ctx context.Context, finalErr error) {
	record := active.record
	ended := time.Now().UTC()
	record.EndedAt = ended
	switch {
	case ctx.Err() != nil:
		record.Result = runstate.SessionStopped
		record.Reason = ""
	case finalErr != nil:
		record.Result = runstate.SessionFailed
		record.Reason = failureReason(finalErr)
	default:
		record.Result = runstate.SessionFinished
		record.Reason = ""
	}
	record.Version = artifactVersion(r.Dir, phase)
	if data, err := readArtifact(r.Dir, phase); err == nil && data != nil {
		record.FingerprintAfter = artifact.Fingerprint(phase, data)
	}
	gitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if commits, err := sessionCommits(gitCtx, r.Root, r.Dir, record.StartedAt, ended); err == nil {
		record.Commits = commits
	}
	active.recordSaveError(runstate.WriteSession(active.path, record))
	active.record = record
	if !active.logOpenFailed && active.saveError != nil {
		r.Progress.Notice("pear could not save the session: " + failureReason(active.saveError))
	}
}

// artifactFingerprints returns the fingerprint of every artifact file that exists.
func artifactFingerprints(dir string) (map[string]string, error) {
	fps := map[string]string{}
	for _, phase := range artifact.Phases() {
		data, err := readArtifact(dir, phase)
		if err != nil {
			return nil, err
		}
		if data == nil {
			continue
		}
		fps[phase.File()] = artifact.Fingerprint(phase, data)
	}
	return fps, nil
}

// artifactVersion returns the version of the phase artifact, or 0 when it is
// missing or cannot be read.
func artifactVersion(dir string, phase artifact.Phase) int {
	docs, _ := artifact.ReadDocuments(dir)
	doc := docs[phase]
	if doc == nil || !doc.Exists() {
		return 0
	}
	version, err := doc.Count("version")
	if err != nil || version <= 0 {
		return 0
	}
	return version
}

// sessionCommits joins the commits in the reflog of HEAD and of the task
// branch between started and ended, by hash, oldest first. A nil result means
// that pear could not read a reflog.
func sessionCommits(ctx context.Context, folder, dir string, started, ended time.Time) ([]runstate.SessionCommit, error) {
	head, headOK, err := git.Reflog(ctx, folder, "HEAD", started, ended)
	if err != nil {
		return nil, err
	}
	var branch []git.ReflogCommit
	branchOK := false
	if task := artifact.LoadPartial(dir); task.Implement != nil && task.Implement.Branch != "" {
		branch, branchOK, err = git.Reflog(ctx, folder, "refs/heads/"+task.Implement.Branch, started, ended)
		if err != nil {
			return nil, err
		}
	}
	if !headOK && !branchOK {
		return nil, nil
	}
	all := slices.Concat(head, branch)
	slices.SortStableFunc(all, func(a, b git.ReflogCommit) int {
		return cmp.Compare(a.At.Unix(), b.At.Unix())
	})
	index := map[string]int{}
	commits := []runstate.SessionCommit{}
	for _, entry := range all {
		if at, ok := index[entry.Hash]; ok {
			commits[at].Agent = commits[at].Agent || entry.Agent
			continue
		}
		index[entry.Hash] = len(commits)
		commits = append(commits, runstate.SessionCommit{Hash: entry.Hash, Agent: entry.Agent})
	}
	return commits, nil
}

// CompleteInterrupted writes the commits of each session of the task in dir
// that has no end and no commits list. It changes nothing else, so the session
// stays interrupted. The caller must hold the task lock. folder is the git
// folder where the agent worked.
func CompleteInterrupted(ctx context.Context, folder, dir string) error {
	logDir := filepath.Join(dir, "logs")
	entries, err := os.ReadDir(logDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read log folder %s: %w", logDir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".live.json") {
			continue
		}
		path := filepath.Join(logDir, name)
		session, ok, err := runstate.ReadSession(path)
		if err != nil || !ok {
			continue
		}
		if session.EndedAt.IsZero() {
			livePath := strings.TrimSuffix(path, ".json") + ".live.json"
			if err := os.Remove(livePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("remove live file %s: %w", livePath, err)
			}
		}
		if !session.EndedAt.IsZero() || session.Commits != nil {
			continue
		}
		commits, err := sessionCommits(ctx, folder, dir, session.StartedAt, time.Now().UTC())
		if err != nil || commits == nil {
			continue
		}
		session.Commits = commits
		if err := runstate.WriteSession(path, session); err != nil {
			return fmt.Errorf("complete session %s: %w", path, err)
		}
	}
	return nil
}
