package worktree

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/config"
)

func TestNormaliseEntries(t *testing.T) {
	cases := []struct {
		name string
		raw  []string
		want []ignoreEntry
	}{
		{
			name: "drops entry below another",
			raw:  []string{"only/", "only/build/", "we ird/", "we ird/a b.log", "only/"},
			want: []ignoreEntry{{path: "only", dir: true}, {path: "we ird", dir: true}},
		},
		{
			name: "keeps siblings",
			raw:  []string{"a/b", "a/c", ".env", "linked"},
			want: []ignoreEntry{{path: ".env"}, {path: "a/b"}, {path: "a/c"}, {path: "linked"}},
		},
		{
			name: "drops parent path forms",
			raw:  []string{"./", "../outside", "/abs", "data/"},
			want: []ignoreEntry{{path: "data", dir: true}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, normaliseEntries(tc.raw))
		})
	}
}

func TestPlanCopy(t *testing.T) {
	cases := []struct {
		name     string
		entries  []string
		source   []string
		dest     []string
		excluded []string
		items    []string
		pyvenv   []string
	}{
		{
			name:    "entry below another is copied once",
			entries: []string{"only/", "only/build/"},
			source:  []string{"only/keep", "only/build/out"},
			items:   []string{"only"},
		},
		{
			name:    "agents work is left out",
			entries: []string{".agents/"},
			source:  []string{".agents/work/M9/spec.md", ".agents/config"},
			items:   []string{".agents/config"},
		},
		{
			name:     "excluded folder is left out",
			entries:  []string{"data/"},
			source:   []string{"data/cache/a", "data/keep/b"},
			excluded: []string{"data/cache"},
			items:    []string{"data/keep"},
		},
		{
			name:     "exclusion deep down replaces folders by children again",
			entries:  []string{"a/"},
			source:   []string{"a/b/c/secret", "a/b/keep", "a/top"},
			excluded: []string{"a/b/c"},
			items:    []string{"a/b/keep", "a/top"},
		},
		{
			name:    "python environment at the top",
			entries: []string{".venv/"},
			source:  []string{".venv/pyvenv.cfg", ".venv/bin/python"},
			pyvenv:  []string{".venv"},
		},
		{
			name:    "python environment inside another ignored folder",
			entries: []string{"deps/"},
			source:  []string{"deps/.venv/pyvenv.cfg", "deps/.venv/bin/python", "deps/pkg/file"},
			items:   []string{"deps/pkg"},
			pyvenv:  []string{"deps/.venv"},
		},
		{
			name:    "python environment from an entry inside it",
			entries: []string{".venv/bin/python"},
			source:  []string{".venv/pyvenv.cfg", ".venv/bin/python"},
			pyvenv:  []string{".venv"},
		},
		{
			name:    "existing file is skipped",
			entries: []string{"a/.env", "a/new"},
			source:  []string{"a/.env", "a/new"},
			dest:    []string{"a/.env"},
			items:   []string{"a/new"},
		},
		{
			name:    "existing folder is merged",
			entries: []string{"node_modules/"},
			source:  []string{"node_modules/pkg/file", "node_modules/pkg/other", "node_modules/top"},
			dest:    []string{"node_modules/pkg/file"},
			items:   []string{"node_modules/pkg/other", "node_modules/top"},
		},
		{
			name:    "existing file blocks a source folder",
			entries: []string{"x/"},
			source:  []string{"x/y"},
			dest:    []string{"x"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, path := range tc.source {
				full := filepath.Join(root, filepath.FromSlash(path))
				require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
				require.NoError(t, os.WriteFile(full, []byte("x"), 0o644))
			}
			entries := normaliseEntries(tc.entries)
			source, err := buildSourceTree(root, entries, tc.excluded)
			require.NoError(t, err)
			dest := treeOf(tc.dest...)
			plan, err := planCopy(context.Background(), entries, source, dest, tc.excluded)
			require.NoError(t, err)
			assert.Equal(t, tc.items, plan.items)
			assert.Equal(t, tc.pyvenv, plan.pyvenv)
		})
	}
}

// treeOf builds a tree from file paths.
func treeOf(paths ...string) *treeNode {
	tree := newTree()
	for _, p := range paths {
		if trim, ok := strings.CutSuffix(p, "/"); ok {
			tree.add(trim, kindDir)
			continue
		}
		tree.add(p, kindFile)
	}
	return tree
}

func TestEnsureCopiesIgnoredFiles(t *testing.T) {
	script := "#!/bin/sh\nset -e\n. ./.env\ntest \"$TOKEN\" = secret\n./node_modules/.bin/tool\n"
	root := newCopyProject(t, ".agents/work/\nnode_modules/\n.env\n", script)
	writeExecutable(t, root, "node_modules/tool/tool.sh", "#!/bin/sh\necho tool-ok\n")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "node_modules", ".bin"), 0o755))
	require.NoError(t, os.Symlink("../tool/tool.sh", filepath.Join(root, "node_modules", ".bin", "tool")))
	writeFileMode(t, filepath.Join(root, ".env"), "TOKEN=secret\n", 0o600)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	link := filepath.Join(folder, "node_modules", ".bin", "tool")
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	target, err := os.Readlink(link)
	require.NoError(t, err)
	assert.Equal(t, "../tool/tool.sh", target)
	envInfo, err := os.Stat(filepath.Join(folder, ".env"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), envInfo.Mode().Perm())
	data, err := os.ReadFile(filepath.Join(folder, ".env"))
	require.NoError(t, err)
	assert.Equal(t, "TOKEN=secret\n", string(data))

	cmd := exec.Command("./test.sh")
	cmd.Dir = folder
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, "tool-ok\n", string(out))
	assert.Empty(t, runGit(t, folder, "status", "--porcelain"))
	assert.Empty(t, runGit(t, root, "status", "--porcelain"))
}

func TestWorktreesDoNotShareChanges(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\nnode_modules/\n.env\n", "#!/bin/sh\n")
	writeExecutable(t, root, "node_modules/pkg/tool.sh", "original\n")
	writeFileMode(t, filepath.Join(root, ".env"), "TOKEN=one\n", 0o600)
	taskOne := makeTask(t, root, "M9")
	taskTwo := makeTask(t, root, "M10")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	first, err := Ensure(context.Background(), Options{Root: root, Dir: taskOne, TaskID: "M9"})
	require.NoError(t, err)
	second, err := Ensure(context.Background(), Options{Root: root, Dir: taskTwo, TaskID: "M10"})
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(first, ".env"), []byte("TOKEN=changed\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(first, "node_modules", "pkg", "tool.sh"), []byte("changed\n"), 0o755))
	for _, dir := range []string{root, second} {
		env, err := os.ReadFile(filepath.Join(dir, ".env"))
		require.NoError(t, err)
		assert.Equal(t, "TOKEN=one\n", string(env))
		tool, err := os.ReadFile(filepath.Join(dir, "node_modules", "pkg", "tool.sh"))
		require.NoError(t, err)
		assert.Equal(t, "original\n", string(tool))
	}
	assert.Empty(t, runGit(t, first, "status", "--porcelain"))
}

func TestCopyDoesNotOverwriteTrackedFileOnOldBranch(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n.env\n", "#!/bin/sh\n")
	runGit(t, root, "checkout", "-b", "feat/m9")
	writeFileMode(t, filepath.Join(root, ".env"), "branch\n", 0o644)
	runGit(t, root, "add", "-f", ".env")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "tracked env")
	runGit(t, root, "checkout", "main-cli")
	writeFileMode(t, filepath.Join(root, ".env"), "checkout\n", 0o600)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9", Branch: "feat/m9",
	})

	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(folder, ".env"))
	require.NoError(t, err)
	assert.Equal(t, "branch\n", string(data))
	assert.Empty(t, runGit(t, folder, "status", "--porcelain"))
	data, err = os.ReadFile(filepath.Join(root, ".env"))
	require.NoError(t, err)
	assert.Equal(t, "checkout\n", string(data))
}

func TestEnsureLeavesOutExcludedFolder(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\ndata/\nbuild/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, "data", "big.bin"), "data", 0o644)
	writeFileMode(t, filepath.Join(root, "build", "out.txt"), "build", 0o644)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Exclude: []string{"data"}},
	})

	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(folder, "data"))
	require.Error(t, err)
	data, err := os.ReadFile(filepath.Join(folder, "build", "out.txt"))
	require.NoError(t, err)
	assert.Equal(t, "build", string(data))
}

func TestEnsureNoticesPythonEnvironment(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n.venv/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, ".venv", "pyvenv.cfg"), "home = /usr/bin\n", 0o644)
	writeFileMode(t, filepath.Join(root, ".venv", "bin", "python"), "python", 0o755)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var notices []string

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Notice: func(lines ...string) { notices = append(notices, lines...) },
	})

	require.NoError(t, err)
	require.Len(t, notices, 2)
	assert.True(t, strings.HasPrefix(notices[0], "pear makes a worktree for M9 in "))
	assert.Equal(t, "pear did not copy the Python environment .venv. Add worktree.setup to pear.yaml to make one.", notices[1])
	_, err = os.Stat(filepath.Join(folder, ".venv"))
	require.Error(t, err)
	_, err = os.Stat(filepath.Join(root, ".venv", "pyvenv.cfg"))
	require.NoError(t, err)
}

func TestEnsureCopiesOtherAgentsFilesButNotTasks(t *testing.T) {
	root := newCopyProject(t, ".agents/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, ".agents", "other.txt"), "other", 0o644)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(folder, ".agents", "other.txt"))
	require.NoError(t, err)
	assert.Equal(t, "other", string(data))
	link := filepath.Join(folder, ".agents", "work", "M9")
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	entries, err := os.ReadDir(filepath.Join(folder, ".agents", "work"))
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.Equal(t, []string{"M9"}, names)
	assert.True(t, slices.Contains(names, "M9"))
}

func newCopyProject(t *testing.T, ignore, script string) string {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init", "-b", "main-cli")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte(ignore), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "test.sh"), []byte(script), 0o755))
	runGit(t, root, "add", ".gitignore", "test.sh")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "initial")
	return root
}

func makeTask(t *testing.T, root, id string) string {
	t.Helper()
	dir := filepath.Join(root, ".agents", "work", id)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "spec.md"), []byte("spec\n"), 0o644))
	return dir
}

func writeFileMode(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), mode))
	require.NoError(t, os.Chmod(path, mode))
}

func writeExecutable(t *testing.T, root, rel, content string) {
	t.Helper()
	writeFileMode(t, filepath.Join(root, filepath.FromSlash(rel)), content, 0o755)
}

func TestEnsureDoesNotOpenExcludedFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a folder with mode 000")
	}
	root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
	secretDir := filepath.Join(root, "data", "pg")
	writeFileMode(t, filepath.Join(secretDir, "secret"), "secret", 0o644)
	require.NoError(t, os.Chmod(secretDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(secretDir, 0o755) })
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Exclude: []string{"data"}},
	})

	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(folder, "data"))
	require.Error(t, err)
}

func TestNormaliseEntriesIsFast(t *testing.T) {
	raw := make([]string, 100000)
	for i := range raw {
		raw[i] = fmt.Sprintf("folder-%03d/file-%06d", i%100, i)
	}
	start := time.Now()
	entries := normaliseEntries(raw)
	elapsed := time.Since(start)

	assert.Len(t, entries, len(raw))
	assert.Less(t, elapsed, time.Second, "normaliseEntries took %s", elapsed)

	entries = normaliseEntries([]string{"only/", "only/build/", "a-b", "a/b", "we ird/a b.log", "we ird/"})
	assert.Equal(t, []ignoreEntry{
		{path: "a-b"},
		{path: "a/b"},
		{path: "only", dir: true},
		{path: "we ird", dir: true},
	}, entries)
}

func TestPlanCopyStopsWithContext(t *testing.T) {
	source := treeOf("dir/file")
	entries := normaliseEntries([]string{"dir/file"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := planCopy(ctx, entries, source, newTree(), nil)

	assert.ErrorIs(t, err, context.Canceled)
}

func TestCopyItemsKeepsFileAndParentTimes(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()
	fileTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	sourceDirTime := fileTime.Add(-time.Hour)
	targetDirTime := fileTime.Add(2 * time.Hour)
	secret := filepath.Join(source, "dir", "secret")
	writeFileMode(t, secret, "secret", 0o644)
	require.NoError(t, os.Chtimes(secret, fileTime, fileTime))
	require.NoError(t, os.Chtimes(filepath.Join(source, "dir"), sourceDirTime, sourceDirTime))
	require.NoError(t, os.MkdirAll(filepath.Join(target, "dir"), 0o755))
	keep := filepath.Join(target, "dir", "tracked")
	require.NoError(t, os.WriteFile(keep, []byte("tracked"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(target, "dir"), targetDirTime, targetDirTime))

	require.NoError(t, copyItems(context.Background(), source, target, []string{"dir/secret"}))

	info, err := os.Stat(filepath.Join(target, "dir", "secret"))
	require.NoError(t, err)
	assert.True(t, fileTime.Equal(info.ModTime()), info.ModTime())
	info, err = os.Stat(filepath.Join(target, "dir"))
	require.NoError(t, err)
	assert.True(t, targetDirTime.Equal(info.ModTime()), info.ModTime())
}

func TestCopyItemsKeepsCreatedParentTimes(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()
	fileTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	parentTime := fileTime.Add(-time.Hour)
	file := filepath.Join(source, "tree", "file")
	writeFileMode(t, file, "data", 0o644)
	require.NoError(t, os.Chtimes(file, fileTime, fileTime))
	require.NoError(t, os.Chtimes(filepath.Join(source, "tree"), parentTime, parentTime))

	require.NoError(t, copyItems(context.Background(), source, target, []string{"tree/file"}))

	info, err := os.Stat(filepath.Join(target, "tree", "file"))
	require.NoError(t, err)
	assert.True(t, fileTime.Equal(info.ModTime()), info.ModTime())
	info, err = os.Stat(filepath.Join(target, "tree"))
	require.NoError(t, err)
	assert.True(t, parentTime.Equal(info.ModTime()), info.ModTime())
}

func TestEnsureNoticesAllPythonEnvironmentsOnce(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n.venv/\ntools/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, ".venv", "pyvenv.cfg"), "home = /usr/bin\n", 0o644)
	writeFileMode(t, filepath.Join(root, ".venv", "bin", "python"), "python", 0o755)
	writeFileMode(t, filepath.Join(root, "tools", ".venv", "pyvenv.cfg"), "home = /usr/bin\n", 0o644)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var notices []string

	_, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Notice: func(lines ...string) { notices = append(notices, lines...) },
	})

	require.NoError(t, err)
	require.Len(t, notices, 2)
	assert.True(t, strings.HasPrefix(notices[0], "pear makes a worktree for M9 in "))
	assert.Equal(t, "pear did not copy the Python environments .venv, tools/.venv. Add worktree.setup to pear.yaml to make them.", notices[1])
}
