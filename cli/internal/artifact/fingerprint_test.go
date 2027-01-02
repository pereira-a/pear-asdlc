package artifact_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestFingerprintIgnoresPearFields(t *testing.T) {
	plan := "---\ntask_id: task-one\nphase: plan\nversion: 1\nreview: pending\n---\n# Plan\nBody.\n"
	planApproved := "---\ntask_id: task-one\nphase: plan\nversion: 1\nreview: approved\n---\n# Plan\nBody.\n"

	t.Run("plan review changes do not change it", func(t *testing.T) {
		want := artifact.Fingerprint(artifact.PhasePlan, []byte(plan))
		assert.Equal(t, want, artifact.Fingerprint(artifact.PhasePlan, []byte(planApproved)))
		approved := artifact.Fingerprint(artifact.PhasePlan, []byte(planApproved))
		assert.Equal(t, approved, artifact.Fingerprint(artifact.PhasePlan, []byte(plan)))
	})

	pr := "---\ntask_id: task-one\nphase: pr\nversion: 1\nstatus: prepared\nreview: pending\napproval: \nfailure: \npr_url: \npr_number: \n---\n# PR\nBody.\n"
	prApproved := "---\ntask_id: task-one\nphase: pr\nversion: 1\nstatus: ready\nreview: approved\napproval: sha256:abc\nfailure: something\npr_url: https://example/pr/1\npr_number: 1\n---\n# PR\nBody.\n"
	t.Run("pr fields pear writes do not change it", func(t *testing.T) {
		want := artifact.Fingerprint(artifact.PhasePR, []byte(pr))
		assert.Equal(t, want, artifact.Fingerprint(artifact.PhasePR, []byte(prApproved)))
	})

	t.Run("a missing pear field added does not change it", func(t *testing.T) {
		prMissing := "---\ntask_id: task-one\nphase: pr\nversion: 1\nstatus: prepared\nreview: pending\napproval: \npr_url: \npr_number: \n---\n# PR\nBody.\n"
		prAdded := "---\ntask_id: task-one\nphase: pr\nversion: 1\nstatus: prepared\nreview: pending\napproval: \npr_url: \npr_number: \nfailure: \n---\n# PR\nBody.\n"
		assert.Equal(t,
			artifact.Fingerprint(artifact.PhasePR, []byte(prMissing)),
			artifact.Fingerprint(artifact.PhasePR, []byte(prAdded)))
	})

	t.Run("any other byte changes it", func(t *testing.T) {
		base := artifact.Fingerprint(artifact.PhasePlan, []byte(plan))
		changedBody := "---\ntask_id: task-one\nphase: plan\nversion: 1\nreview: pending\n---\n# Plan\nBody!\n"
		changedField := "---\ntask_id: task-one\nphase: plan\nversion: 2\nreview: pending\n---\n# Plan\nBody.\n"
		assert.NotEqual(t, base, artifact.Fingerprint(artifact.PhasePlan, []byte(changedBody)))
		assert.NotEqual(t, base, artifact.Fingerprint(artifact.PhasePlan, []byte(changedField)))
	})

	t.Run("no valid frontmatter hashes all bytes", func(t *testing.T) {
		data := []byte("plain text without frontmatter\n")
		sum := sha256.Sum256(data)
		assert.Equal(t, fmt.Sprintf("sha256:%x", sum), artifact.Fingerprint(artifact.PhasePlan, data))
	})

	t.Run("phase without pear fields hashes all bytes", func(t *testing.T) {
		data := []byte("---\nreview: pending\n---\nbody\n")
		sum := sha256.Sum256(data)
		assert.Equal(t, fmt.Sprintf("sha256:%x", sum), artifact.Fingerprint(artifact.PhaseIngest, data))
	})

	t.Run("approval and rejection on real files keep the fingerprint", func(t *testing.T) {
		dir := t.TempDir()
		planPath := filepath.Join(dir, "plan.md")
		require.NoError(t, os.WriteFile(planPath, []byte(plan), 0o644))
		before := artifact.Fingerprint(artifact.PhasePlan, []byte(plan))
		require.NoError(t, artifact.SetReview(dir, artifact.ReviewApproved))
		approved, err := os.ReadFile(planPath)
		require.NoError(t, err)
		assert.Equal(t, before, artifact.Fingerprint(artifact.PhasePlan, approved))
		_, err = artifact.RejectApproval(dir, []byte(plan))
		require.NoError(t, err)
		rejected, err := os.ReadFile(planPath)
		require.NoError(t, err)
		assert.NotEqual(t, string(approved), string(rejected))
		assert.Equal(t, before, artifact.Fingerprint(artifact.PhasePlan, rejected))
	})
}
