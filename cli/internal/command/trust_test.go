package command_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTrustFile(t *testing.T, folder string, value any) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".pi", "agent", "trust.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	data, err := json.Marshal(map[string]any{folder: value})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o644))
}

func setupTrustTask(t *testing.T) (root, specPath, dir string) {
	t.Helper()
	root = setupRunRepo(t)
	commitRunFile(t, root, "base.txt", "one")
	specPath = writeSpec(t)
	dir = runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	return root, specPath, dir
}

func TestRunPassesTrustToPi(t *testing.T) {
	cases := []struct {
		name  string
		value bool
		flag  string
	}{
		{name: "trusted", value: true, flag: "--approve"},
		{name: "refused", value: false, flag: "--no-approve"},
	}
	for _, tc := range cases {
		for _, linked := range []bool{false, true} {
			name := tc.name
			if linked {
				name += " through a link"
			}
			t.Run(name, func(t *testing.T) {
				root, specPath, dir := setupTrustTask(t)
				realRoot, err := filepath.EvalSymlinks(root)
				require.NoError(t, err)
				writeTrustFile(t, realRoot, tc.value)
				fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))
				if linked {
					link := filepath.Join(t.TempDir(), "checkout-link")
					require.NoError(t, os.Symlink(root, link))
					t.Chdir(link)
				}

				_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)

				require.Error(t, err)
				args := fake.args(1)
				assert.Contains(t, args, tc.flag)
				assert.Less(t, indexOf(args, tc.flag), len(args)-1, "the option goes before the prompt")
			})
		}
	}

	t.Run("same option when a session continues", func(t *testing.T) {
		root, specPath, dir := setupTrustTask(t)
		realRoot, err := filepath.EvalSymlinks(root)
		require.NoError(t, err)
		writeTrustFile(t, realRoot, false)
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now())
		fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1)))
		link := filepath.Join(t.TempDir(), "checkout-link")
		require.NoError(t, os.Symlink(root, link))
		t.Chdir(link)

		_, _, err = runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		args := fake.args(1)
		assert.Contains(t, args, "--session")
		assert.Contains(t, args, "s-plan")
		assert.Contains(t, args, "--no-approve")
		assert.Less(t, indexOf(args, "--no-approve"), len(args)-1, "the option goes before the prompt")
	})
}

func TestRunNoticesBrokenTrustFileOnce(t *testing.T) {
	root, specPath, dir := setupTrustTask(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	trustPath := filepath.Join(home, ".pi", "agent", "trust.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(trustPath), 0o755))
	require.NoError(t, os.WriteFile(trustPath, []byte("{broken"), 0o644))
	fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))
	link := filepath.Join(t.TempDir(), "checkout-link")
	require.NoError(t, os.Symlink(root, link))
	t.Chdir(link)

	stdout, stderr, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Equal(t, 1, strings.Count(stdout+stderr, "pear could not read the pi trust file"))
	args := fake.args(1)
	assert.NotContains(t, args, "--approve")
	assert.NotContains(t, args, "--no-approve")
}

func indexOf(items []string, want string) int {
	for i, item := range items {
		if item == want {
			return i
		}
	}
	return -1
}
