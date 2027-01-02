package artifact_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func partialIngest() string {
	return "---\ntask_id: task-one\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\n---\n"
}

func partialResearch() string {
	return "---\ntask_id: task-one\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n"
}

func partialDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "task-one")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	return dir
}

func writePartial(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func TestFileErrorsReturnsAllFiles(t *testing.T) {
	dir := partialDir(t)
	writePartial(t, dir, "ingest.md", "---\ntask_id: task-one\nphase: ingest\nversion: 1\nstatus: complete\ngate: maybe\nblocking_questions: 0\n---\n")
	writePartial(t, dir, "research.md", "---\ntask_id: task-one\n")
	writePartial(t, dir, "plan.md", "---\ntask_id: task-one\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: maybe\ndecisions_for_review: 0\n---\n")

	_, err := artifact.Load(dir)
	require.Error(t, err)
	var files []string
	for _, fileErr := range artifact.FileErrors(err) {
		files = append(files, fileErr.File)
	}
	slices.Sort(files)
	assert.Equal(t, []string{"ingest.md", "plan.md", "research.md"}, files)
}

func TestLoadPartialLeavesOutBrokenFiles(t *testing.T) {
	dir := partialDir(t)
	writePartial(t, dir, "ingest.md", partialIngest())
	writePartial(t, dir, "research.md", partialResearch())
	writePartial(t, dir, "plan.md", "---\ntask_id: task-one\n")

	_, err := artifact.Load(dir)
	require.Error(t, err)

	task := artifact.LoadPartial(dir)

	require.NotNil(t, task.Ingest)
	require.NotNil(t, task.Research)
	assert.Nil(t, task.Plan)
	assert.False(t, task.Documents[artifact.PhasePlan].Exists())
	assert.Equal(t, "task-one", task.ID)
}

func TestLoadPartialWithoutErrors(t *testing.T) {
	dir := partialDir(t)
	writePartial(t, dir, "ingest.md", partialIngest())
	writePartial(t, dir, "research.md", partialResearch())

	want, err := artifact.Load(dir)
	require.NoError(t, err)
	assert.Equal(t, want, artifact.LoadPartial(dir))
}
