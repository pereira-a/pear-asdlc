package run

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestAutomaticWhy(t *testing.T) {
	base := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	session := func(phase artifact.Phase, result string, started time.Time) runstate.Session {
		return runstate.Session{Phase: string(phase), Result: result, StartedAt: started}
	}

	cases := []struct {
		name        string
		phase       artifact.Phase
		hasArtifact bool
		retry       bool
		sessions    []runstate.Session
		want        sessionWhy
	}{
		{name: "retry wins", phase: artifact.PhaseImplement, hasArtifact: true, retry: true,
			sessions: []runstate.Session{session(artifact.PhaseImplement, runstate.SessionFailed, base)}, want: whyRetry},
		{name: "resumed after failed", phase: artifact.PhaseImplement, hasArtifact: true,
			sessions: []runstate.Session{session(artifact.PhaseImplement, runstate.SessionFailed, base)}, want: whyResumed},
		{name: "resumed after stopped", phase: artifact.PhasePlan, hasArtifact: true,
			sessions: []runstate.Session{session(artifact.PhasePlan, runstate.SessionStopped, base)}, want: whyResumed},
		{name: "resumed after an interrupted session", phase: artifact.PhasePlan, hasArtifact: true,
			sessions: []runstate.Session{session(artifact.PhasePlan, "", base)}, want: whyResumed},
		{name: "newest session decides", phase: artifact.PhasePlan, hasArtifact: true,
			sessions: []runstate.Session{
				session(artifact.PhasePlan, runstate.SessionFailed, base),
				session(artifact.PhasePlan, runstate.SessionFinished, base.Add(time.Minute)),
			}, want: whyInputChange},
		{name: "another phase does not count", phase: artifact.PhasePlan, hasArtifact: true,
			sessions: []runstate.Session{session(artifact.PhaseResearch, runstate.SessionFailed, base)}, want: whyInputChange},
		{name: "first run without an artifact", phase: artifact.PhaseIngest, hasArtifact: false,
			sessions: []runstate.Session{session(artifact.PhaseIngest, runstate.SessionFinished, base)}, want: whyFirstRun},
		{name: "input changed with an artifact", phase: artifact.PhasePlan, hasArtifact: true,
			sessions: []runstate.Session{session(artifact.PhasePlan, runstate.SessionFinished, base)}, want: whyInputChange},
		{name: "no session file and an artifact", phase: artifact.PhasePlan, hasArtifact: true, want: whyInputChange},
		{name: "no session file and no artifact", phase: artifact.PhasePlan, hasArtifact: false, want: whyFirstRun},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := automaticWhy(tc.phase, tc.hasArtifact, tc.retry, tc.sessions)
			assert.Equal(t, tc.want, got)
		})
	}
}
