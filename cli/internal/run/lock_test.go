package run

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestFormatTime(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local)
	sameDay := time.Date(2027, 1, 2, 9, 12, 0, 0, time.Local)
	otherDay := time.Date(2027, 1, 1, 9, 12, 0, 0, time.Local)

	assert.Equal(t, "09:12", formatTime(sameDay, now))
	assert.Equal(t, "2027-01-01 09:12", formatTime(otherDay, now))
}

func TestHeldErrorMessage(t *testing.T) {
	today := time.Now()
	sameDay := today.Truncate(time.Minute)
	cases := []struct {
		name  string
		phase string
		since time.Time
		want  string
	}{
		{name: "without phase", want: "M9 already runs."},
		{name: "without time", phase: "implement", want: "M9 already runs: implement."},
		{name: "same day", phase: "implement", since: sameDay,
			want: "M9 already runs: implement, since " + sameDay.Local().Format("15:04") + "."},
		{name: "another day", phase: "implement", since: sameDay.AddDate(0, 0, -2),
			want: "M9 already runs: implement, since " + sameDay.AddDate(0, 0, -2).Local().Format("2006-01-02 15:04") + "."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &HeldError{TaskID: "M9", Phase: tc.phase, Since: tc.since}
			assert.Equal(t, tc.want, err.Error())
		})
	}
}

func TestFailureReason(t *testing.T) {
	cause := errors.New("implement: pi did not change implement.md")
	phaseErr := &PhaseError{Phase: artifact.PhaseImplement, Cause: cause, LogPath: "/tmp/log"}
	assert.Equal(t, "pi did not change implement.md", failureReason(phaseErr))
	assert.Equal(t, "pi: model failed", failureReason(errors.New("pi: model\nfailed")))
}

func TestWorkStopWithoutSessionRestoresRecord(t *testing.T) {
	dir := t.TempDir()
	old := runstate.State{
		Phase: "plan", PID: 99, StartedAt: time.Now().Add(-time.Hour).UTC(),
		EndedAt: time.Now().Add(-time.Minute).UTC(), Result: runstate.ResultEnded,
	}
	require.NoError(t, runstate.Write(dir, old))
	r := &Runner{Dir: dir, TaskID: "M9"}
	ctx, cancel := context.WithCancel(context.Background())
	err := r.work(ctx, func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	})
	require.Error(t, err)
	got, ok, readErr := runstate.Read(dir)
	require.NoError(t, readErr)
	require.True(t, ok)
	assert.Equal(t, old, got)
}

func TestWorkStopWithoutSessionRemovesNewRecord(t *testing.T) {
	dir := t.TempDir()
	r := &Runner{Dir: dir, TaskID: "M9"}
	ctx, cancel := context.WithCancel(context.Background())
	err := r.work(ctx, func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	})
	require.Error(t, err)
	_, err = os.Stat(runstate.StatePath(dir))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestHeldErrorIgnoresARecordWithAnEnd(t *testing.T) {
	dir := t.TempDir()
	ended := time.Now().UTC().Add(-time.Minute)
	require.NoError(t, runstate.Write(dir, runstate.State{
		Phase: "plan", StartedAt: ended.Add(-time.Minute), EndedAt: ended,
		Result: runstate.ResultEnded,
	}))
	r := &Runner{Dir: dir, TaskID: "M9"}

	err := r.heldError()

	assert.Equal(t, "M9 already runs.", err.Error())
}

var _ func(context.Context, artifact.Phase, string) error = (&Runner{}).SendFeedback
