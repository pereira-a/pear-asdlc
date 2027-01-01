package command

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

type failingWriter struct {
	err error
}

func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestReportJoinsWriteError(t *testing.T) {
	writeErr := errors.New("terminal write failed")
	mainErr := errors.New("main failed")
	c := &conversation{ui: ui.New(failingWriter{err: writeErr}, failingWriter{err: writeErr})}

	err := c.report(mainErr)
	require.ErrorIs(t, err, mainErr)
	require.ErrorIs(t, err, writeErr)
	require.ErrorIs(t, c.report(nil), writeErr)
}

func TestCheckFeedback(t *testing.T) {
	otherErr := errors.New("read failed")
	cases := []struct {
		name        string
		text        string
		err         error
		wantText    string
		wantSent    bool
		wantErr     error
		wantMessage bool
	}{
		{name: "text", text: "hello", wantText: "hello", wantSent: true},
		{name: "white space", text: " \n\t ", wantMessage: true},
		{name: "cancelled", err: ui.ErrCancelled},
		{name: "interrupted", err: ui.ErrInterrupted, wantErr: errStopped},
		{name: "other error", err: otherErr, wantErr: otherErr},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			c := &conversation{ui: ui.New(&out, &errOut)}
			text, sent, err := c.checkFeedback(tc.text, tc.err)
			assert.Equal(t, tc.wantText, text)
			assert.Equal(t, tc.wantSent, sent)
			if tc.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			if tc.wantMessage {
				assert.Contains(t, out.String(), "The feedback is empty. Nothing was sent.")
			} else {
				assert.Empty(t, out.String())
			}
		})
	}
}
