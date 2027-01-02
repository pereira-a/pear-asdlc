package run

import (
	"context"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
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
	path   string
	record runstate.Session
}

// resolveWhy picks the automatic reason for a normal run of phase.
func (r *Runner) resolveWhy(phase artifact.Phase, hasArtifact, retry bool) (sessionWhy, error) {
	if retry {
		return automaticWhy(phase, hasArtifact, true, nil), nil
	}
	sessions, err := runstate.Sessions(r.Dir)
	if err != nil {
		return "", err
	}
	return automaticWhy(phase, hasArtifact, false, sessions), nil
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
func (r *Runner) startSession(phase artifact.Phase, logPath string, started time.Time, why sessionWhy) (*activeSession, error) {
	fingerprints, err := artifactFingerprints(r.Dir)
	if err != nil {
		return nil, err
	}
	record := runstate.Session{
		Phase:        string(phase),
		Why:          string(why),
		Model:        r.Config.Model(phase),
		StartedAt:    started,
		Fingerprints: fingerprints,
	}
	path := runstate.SessionPath(logPath)
	if err := runstate.WriteSession(path, record); err != nil {
		return nil, err
	}
	return &activeSession{path: path, record: record}, nil
}

// finishSession completes the session file on every way out.
func (r *Runner) finishSession(active *activeSession, phase artifact.Phase, ctx context.Context, finalErr error) {
	record := active.record
	record.EndedAt = time.Now().UTC()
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
	if err := runstate.WriteSession(active.path, record); err != nil {
		return
	}
	active.record = record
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
