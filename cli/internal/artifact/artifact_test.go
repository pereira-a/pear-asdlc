package artifact_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestParsePhase(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    artifact.Phase
		wantErr bool
	}{
		{name: "ingest", input: "ingest", want: artifact.PhaseIngest},
		{name: "research", input: "research", want: artifact.PhaseResearch},
		{name: "plan", input: "plan", want: artifact.PhasePlan},
		{name: "implement", input: "implement", want: artifact.PhaseImplement},
		{name: "verify", input: "verify", want: artifact.PhaseVerify},
		{name: "pr", input: "pr", want: artifact.PhasePR},
		{name: "empty", input: "", wantErr: true},
		{name: "uppercase plan", input: "Plan", wantErr: true},
		{name: "other", input: "other", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			phase, err := artifact.ParsePhase(tc.input)

			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), fmt.Sprintf("%q", tc.input))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, phase)
		})
	}
}
