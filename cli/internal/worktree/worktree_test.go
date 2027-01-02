package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "pear-worktree-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

func TestDir(t *testing.T) {
	root := t.TempDir()
	resolved, err := filepath.EvalSymlinks(root)
	require.NoError(t, err)
	sum := sha256.Sum256([]byte(resolved))
	repo := filepath.Base(resolved) + "-" + hex.EncodeToString(sum[:])[:8]
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)

	got, err := Dir(root, "M9")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(data, "pear", "worktrees", repo, "M9"), got)

	linkParent := t.TempDir()
	link := filepath.Join(linkParent, "link")
	require.NoError(t, os.Symlink(root, link))
	viaLink, err := Dir(link, "M9")
	require.NoError(t, err)
	assert.Equal(t, got, viaLink)

	t.Run("relative XDG_DATA_HOME is ignored", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_DATA_HOME", "relative/data")

		got, err := Dir(root, "M9")
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(got, filepath.Join(home, ".local", "share", "pear", "worktrees")), got)
	})

	t.Run("invalid task ID", func(t *testing.T) {
		_, err := Dir(root, "../other")
		require.Error(t, err)
	})
}

func TestEnsureMakesWorktreeAndLink(t *testing.T) {
	for _, ignored := range []bool{true, false} {
		t.Run(fmt.Sprintf("gitignore %v", ignored), func(t *testing.T) {
			root, taskDir, head := newProject(t, ignored)
			t.Setenv("XDG_DATA_HOME", t.TempDir())

			folder, err := Ensure(context.Background(), Options{
				Root: root, Dir: taskDir, TaskID: "M9",
			})

			require.NoError(t, err)
			want, err := Dir(root, "M9")
			require.NoError(t, err)
			assert.Equal(t, want, folder)
			info, ok, err := Read(taskDir)
			require.NoError(t, err)
			require.True(t, ok)
			assert.Equal(t, want, info.Path)
			assert.NotEmpty(t, info.StartBranch)
			assert.Equal(t, head, info.StartCommit)
			assert.False(t, info.ReadyAt.IsZero())

			gotHead, err := git.HeadCommit(context.Background(), folder)
			require.NoError(t, err)
			assert.Equal(t, head, gotHead)
			branch, err := git.CurrentBranch(context.Background(), folder)
			require.NoError(t, err)
			assert.Empty(t, branch)

			link := filepath.Join(folder, ".agents", "work", "M9")
			target, err := os.Readlink(link)
			require.NoError(t, err)
			assert.True(t, filepath.IsAbs(target))
			assert.Equal(t, taskDir, target)
			data, err := os.ReadFile(filepath.Join(link, "spec.md"))
			require.NoError(t, err)
			assert.Equal(t, "spec\n", string(data))

			status := runGit(t, folder, "status", "--porcelain")
			assert.Empty(t, status)

			exclude, err := git.GitPath(context.Background(), root, "info/exclude")
			require.NoError(t, err)
			data, err = os.ReadFile(exclude)
			require.NoError(t, err)
			assert.Equal(t, ignored == false, strings.Contains(string(data), "/.agents/work/M9"))
		})
	}
}

func TestEnsureUsesExistingWorktreeWithoutMetadata(t *testing.T) {
	root, taskDir, _ := newProject(t, true)
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	target, err := Dir(root, "M9")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(target, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, "marker"), []byte("keep"), 0o644))

	folder, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	assert.Equal(t, target, folder)
	_, ok, err := Read(taskDir)
	require.NoError(t, err)
	assert.False(t, ok)
	content, err := os.ReadFile(filepath.Join(target, "marker"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(content))
}

func TestEnsureRemovesUnfinishedWorktreeAndKeepsTaskFiles(t *testing.T) {
	root, taskDir, head := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	target, err := Dir(root, "M9")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, git.WorktreeAdd(context.Background(), root, target, "", head))
	require.NoError(t, os.MkdirAll(filepath.Join(target, ".agents", "work"), 0o755))
	require.NoError(t, os.Symlink(taskDir, filepath.Join(target, ".agents", "work", "M9")))
	require.NoError(t, Write(taskDir, Info{Path: target, StartCommit: head}))

	folder, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	assert.Equal(t, target, folder)
	data, err := os.ReadFile(filepath.Join(taskDir, "spec.md"))
	require.NoError(t, err)
	assert.Equal(t, "spec\n", string(data))
	link := filepath.Join(folder, ".agents", "work", "M9")
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	infoFile, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, infoFile.ReadyAt.IsZero())
	list := runGit(t, root, "worktree", "list", "--porcelain")
	assert.Equal(t, 1, strings.Count(list, "worktree "+target))
}

func TestEnsureIgnoresMetadataPathForDeletion(t *testing.T) {
	root, taskDir, head := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	victim := filepath.Join(t.TempDir(), "victim")
	require.NoError(t, os.MkdirAll(victim, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(victim, "file"), []byte("keep"), 0o644))
	require.NoError(t, Write(taskDir, Info{Path: victim, StartCommit: head}))

	_, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(victim, "file"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(data))
}

func TestEnsureMakesGoneWorktreeAgain(t *testing.T) {
	root, taskDir, head := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	first, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})
	require.NoError(t, err)
	info, _, err := Read(taskDir)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(first))

	second, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	assert.Equal(t, first, second)
	got, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, info.Path, got.Path)
	assert.Equal(t, info.StartBranch, got.StartBranch)
	assert.Equal(t, head, got.StartCommit)
	assert.False(t, got.ReadyAt.IsZero())
	gotHead, err := git.HeadCommit(context.Background(), second)
	require.NoError(t, err)
	assert.Equal(t, head, gotHead)
}

func TestEnsureBranchTask(t *testing.T) {
	t.Run("from 1.0 without start branch", func(t *testing.T) {
		root, taskDir, _ := newProject(t, true)
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		runGit(t, root, "checkout", "-b", "feat/m9")
		tip := commitFile(t, root, "feature", "feat\n")
		runGit(t, root, "checkout", "main-cli")

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9", Branch: "feat/m9",
		})

		require.NoError(t, err)
		info, _, err := Read(taskDir)
		require.NoError(t, err)
		assert.Empty(t, info.StartBranch)
		assert.Equal(t, tip, info.StartCommit)
		branch, err := git.CurrentBranch(context.Background(), folder)
		require.NoError(t, err)
		assert.Equal(t, "feat/m9", branch)
	})

	t.Run("checkout is on the branch", func(t *testing.T) {
		root, taskDir, _ := newProject(t, true)
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		runGit(t, root, "checkout", "-b", "feat/m9")

		_, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9", Branch: "feat/m9",
		})

		require.EqualError(t, err, "Your checkout is on feat/m9. Switch it to another branch, then run pear run M9 <spec> again.")
	})

	t.Run("missing branch", func(t *testing.T) {
		root, taskDir, _ := newProject(t, true)
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		_, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9", Branch: "feat/m9",
		})

		require.EqualError(t, err, "The branch feat/m9 does not exist.")
	})

	t.Run("gone folder with ready_at keeps start branch", func(t *testing.T) {
		root, taskDir, base := newProject(t, true)
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		runGit(t, root, "checkout", "-b", "feat/m9")
		firstTip := commitFile(t, root, "feature", "one\n")
		runGit(t, root, "checkout", "main-cli")
		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9", Branch: "feat/m9",
		})
		require.NoError(t, err)
		info, _, err := Read(taskDir)
		require.NoError(t, err)
		info.StartBranch = "main-cli"
		info.StartCommit = base
		require.NoError(t, Write(taskDir, info))
		require.NoError(t, os.RemoveAll(folder))
		require.NoError(t, git.WorktreePrune(context.Background(), root))
		runGit(t, root, "checkout", "feat/m9")
		secondTip := commitFile(t, root, "feature", "two\n")
		runGit(t, root, "checkout", "main-cli")

		folder, err = Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9", Branch: "feat/m9",
		})

		require.NoError(t, err)
		got, _, err := Read(taskDir)
		require.NoError(t, err)
		assert.Equal(t, "main-cli", got.StartBranch)
		assert.Equal(t, base, got.StartCommit)
		assert.NotEqual(t, firstTip, secondTip)
		head, err := git.HeadCommit(context.Background(), folder)
		require.NoError(t, err)
		assert.Equal(t, secondTip, head)
	})
}

func TestEnsureTaskFolderCommitted(t *testing.T) {
	root, taskDir, _ := newProject(t, false)
	runGit(t, root, "add", ".agents/work/M9/spec.md")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "commit task")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	_, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.EqualError(t, err, ".agents/work/M9 is committed in git, so pear cannot link it into a worktree. Remove it from git, and add .agents/work/ to .gitignore.")
}

func TestEnsureWithoutCommitUsesCheckout(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init")
	taskDir := filepath.Join(root, ".agents", "work", "M9")
	require.NoError(t, os.MkdirAll(taskDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(taskDir, "spec.md"), []byte("spec\n"), 0o644))
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	assert.Equal(t, root, folder)
	_, ok, err := Read(taskDir)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestEnsureIdempotent(t *testing.T) {
	root, taskDir, _ := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	first, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(first, "extra"), []byte("keep"), 0o644))

	second, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	assert.Equal(t, first, second)
	data, err := os.ReadFile(filepath.Join(second, "extra"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(data))
}

func TestAddExcludeLineKeepsLastLineAndAddsOnce(t *testing.T) {
	root, _, _ := newProject(t, false)
	ctx := context.Background()
	path, err := git.GitPath(ctx, root, "info/exclude")
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Dir(path)))
	require.NoError(t, addExcludeLine(ctx, root, "/.agents/work/M9"))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "/.agents/work/M9\n", string(data))

	require.NoError(t, os.WriteFile(path, []byte("last line"), 0o640))
	require.NoError(t, os.Chmod(path, 0o640))
	require.NoError(t, addExcludeLine(ctx, root, "/.agents/work/M9"))
	require.NoError(t, addExcludeLine(ctx, root, "/.agents/work/M9"))
	data, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "last line\n/.agents/work/M9\n", string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
}

func newProject(t *testing.T, gitignore bool) (root, taskDir, head string) {
	t.Helper()
	root = t.TempDir()
	runGit(t, root, "init", "-b", "main-cli")
	if gitignore {
		require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".agents/work/\n"), 0o644))
		runGit(t, root, "add", ".gitignore")
		runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "commit", "-m", "initial")
	} else {
		require.NoError(t, os.WriteFile(filepath.Join(root, "file.txt"), []byte("one\n"), 0o644))
		runGit(t, root, "add", "file.txt")
		runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "commit", "-m", "initial")
	}
	head = runGit(t, root, "rev-parse", "HEAD")
	taskDir = filepath.Join(root, ".agents", "work", "M9")
	require.NoError(t, os.MkdirAll(taskDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(taskDir, "spec.md"), []byte("spec\n"), 0o644))
	return root, taskDir, head
}

func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	runGit(t, dir, "add", name)
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", content)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

func worktreeEntries(t *testing.T, folder string) []string {
	t.Helper()
	var entries []string
	err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		if rel == "." || rel == ".git" {
			return nil
		}
		entries = append(entries, filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	return entries
}

func TestEnsureLeavesOutExcludedPathsInsideIgnoredFolders(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\ndata/\nnode_modules/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, "data", "small"), "small", 0o644)
	writeFileMode(t, filepath.Join(root, "data", "big", "blob"), "blob", 0o644)
	writeFileMode(t, filepath.Join(root, "node_modules", "pkg", "index.js"), "index", 0o644)
	writeFileMode(t, filepath.Join(root, "node_modules", ".cache", "x"), "cache", 0o644)
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Exclude: []string{"data/big", "node_modules/.cache"}},
	})

	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(folder, "data", "small"))
	assert.FileExists(t, filepath.Join(folder, "node_modules", "pkg", "index.js"))
	assert.NoDirExists(t, filepath.Join(folder, "data", "big"))
	assert.NoDirExists(t, filepath.Join(folder, "node_modules", ".cache"))
}

func TestEnsureLeavesOutExcludedPathWithoutOpeningIt(t *testing.T) {
	t.Run("folder with mode 000", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can read a folder with mode 000")
		}
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "ok"), "ok", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "pg", "blob"), "blob", 0o644)
		require.NoError(t, os.Chmod(filepath.Join(root, "data", "pg"), 0o000))
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "data", "pg"), 0o755) })
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/pg"}},
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "data", "ok"))
		assert.NoDirExists(t, filepath.Join(folder, "data", "pg"))
	})

	t.Run("excluded path one level deeper", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "top"), "top", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "a", "keep"), "keep", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "a", "b", "secret"), "secret", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/a/b"}},
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "data", "top"))
		assert.FileExists(t, filepath.Join(folder, "data", "a", "keep"))
		assert.NoDirExists(t, filepath.Join(folder, "data", "a", "b"))
	})
}

func TestEnsureExcludesVariousPaths(t *testing.T) {
	t.Run("file inside ignored folder", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "keep.txt"), "keep", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "secret.txt"), "secret", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/secret.txt"}},
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "data", "keep.txt"))
		assert.NoFileExists(t, filepath.Join(folder, "data", "secret.txt"))
	})

	t.Run("path that does not exist", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "ok"), "ok", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/missing"}},
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "data", "ok"))
	})

	t.Run("trailing slash", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "keep"), "keep", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "big", "x"), "x", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/big/"}},
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "data", "keep"))
		assert.NoDirExists(t, filepath.Join(folder, "data", "big"))
	})

	t.Run("path above an ignored folder", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ntools/build/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "tools", "build", "out"), "out", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"tools"}},
		})

		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(folder, "tools"))
	})

	t.Run("name that only starts the same", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "big", "a"), "a", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "bigger", "b"), "b", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/big"}},
		})

		require.NoError(t, err)
		assert.NoFileExists(t, filepath.Join(folder, "data", "big", "a"))
		assert.FileExists(t, filepath.Join(folder, "data", "bigger", "b"))
	})
}

func TestEnsureCopiesAgentsNotesButNoTasks(t *testing.T) {
	root := newCopyProject(t, ".agents/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, ".agents", "notes", "x"), "notes", 0o644)
	taskDir := makeTask(t, root, "M9")
	writeArtifactFile(t, filepath.Join(root, ".agents", "work", "M10", "spec.md"), "m10")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	folder, err := Ensure(context.Background(), Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(folder, ".agents", "notes", "x"))
	require.NoError(t, err)
	assert.Equal(t, "notes", string(data))
	entries, err := os.ReadDir(filepath.Join(folder, ".agents", "work"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "M9", entries[0].Name())
	info, err := os.Lstat(filepath.Join(folder, ".agents", "work", "M9"))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	assert.NoDirExists(t, filepath.Join(folder, ".agents", "work", "M10"))
}

func TestEnsureNoticesPythonEnvironmentInIgnoredFolder(t *testing.T) {
	t.Run("inside an ignored folder", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndeps/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "deps", ".venv", "pyvenv.cfg"), "home = /usr/bin\n", 0o644)
		writeFileMode(t, filepath.Join(root, "deps", ".venv", "bin", "python"), "python", 0o755)
		writeFileMode(t, filepath.Join(root, "deps", "pkg", "file"), "file", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		var notices []string

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Notice: func(lines ...string) { notices = append(notices, lines...) },
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "deps", "pkg", "file"))
		assert.NoDirExists(t, filepath.Join(folder, "deps", ".venv"))
		require.Len(t, notices, 2)
		assert.Equal(t, "pear did not copy the Python environment deps/.venv. Add worktree.setup to pear.yaml to make one.", notices[1])
	})

	t.Run("excluded environment gives no notice", func(t *testing.T) {
		root := newCopyProject(t, ".agents/work/\ndata/\n", "#!/bin/sh\n")
		writeFileMode(t, filepath.Join(root, "data", "venv", "pyvenv.cfg"), "home = /usr/bin\n", 0o644)
		writeFileMode(t, filepath.Join(root, "data", "venv", "bin", "python"), "python", 0o755)
		writeFileMode(t, filepath.Join(root, "data", "keep"), "keep", 0o644)
		taskDir := makeTask(t, root, "M9")
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		var notices []string

		folder, err := Ensure(context.Background(), Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Exclude: []string{"data/venv"}},
			Notice:   func(lines ...string) { notices = append(notices, lines...) },
		})

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(folder, "data", "keep"))
		assert.NoDirExists(t, filepath.Join(folder, "data", "venv"))
		require.Len(t, notices, 1)
	})
}

func TestEnsureExcludesAllTogetherCompleteFileList(t *testing.T) {
	root := newCopyProject(t, ".agents/\ndata/\nnode_modules/\ntools/build/\ndeps/\n", "#!/bin/sh\n")
	files := map[string]string{
		".agents/notes/x":           "notes",
		".agents/work/M10/spec.md":  "m10",
		"data/small":                "small",
		"data/big/blob":             "blob",
		"data/a/b/secret":           "secret",
		"data/a/keep":               "keep",
		"data/top":                  "top",
		"data/secret.txt":           "secret",
		"data/bigger/b":             "b",
		"data/venv/pyvenv.cfg":      "home = /usr/bin\n",
		"node_modules/pkg/index.js": "index",
		"node_modules/.cache/x":     "cache",
		"tools/build/out":           "out",
		"deps/.venv/pyvenv.cfg":     "home = /usr/bin\n",
		"deps/.venv/bin/python":     "python",
		"deps/file":                 "file",
	}
	for name, content := range files {
		writeArtifactFile(t, filepath.Join(root, filepath.FromSlash(name)), content)
	}
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var notices []string

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Exclude: []string{
			"data/big", "data/a/b", "data/secret.txt", "data/missing",
			"data/big/", "data/venv", "node_modules/.cache", "tools",
		}},
		Notice: func(lines ...string) { notices = append(notices, lines...) },
	})

	require.NoError(t, err)
	expected := []string{
		".agents",
		".agents/notes",
		".agents/notes/x",
		".agents/work",
		".agents/work/M9",
		".gitignore",
		"data",
		"data/a",
		"data/a/keep",
		"data/bigger",
		"data/bigger/b",
		"data/small",
		"data/top",
		"deps",
		"deps/file",
		"node_modules",
		"node_modules/pkg",
		"node_modules/pkg/index.js",
		"test.sh",
	}
	assert.Equal(t, expected, worktreeEntries(t, folder))
	require.Len(t, notices, 2)
	assert.Equal(t, "pear did not copy the Python environment deps/.venv. Add worktree.setup to pear.yaml to make one.", notices[1])
}

func writeArtifactFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func writeTaskSession(t *testing.T, taskDir string) {
	t.Helper()
	logPath := filepath.Join(taskDir, "logs", "plan-20270101T000000.000Z.jsonl")
	require.NoError(t, runstate.WriteSession(runstate.SessionPath(logPath), runstate.Session{
		Phase: "plan", StartedAt: time.Now().Add(-time.Hour).UTC(),
	}))
}

func TestEnsureKeepsStartAcrossFailuresAfterSession(t *testing.T) {
	root, taskDir, base := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := context.Background()
	folder, err := Ensure(ctx, Options{Root: root, Dir: taskDir, TaskID: "M9"})
	require.NoError(t, err)
	info, _, err := Read(taskDir)
	require.NoError(t, err)
	require.Equal(t, "main-cli", info.StartBranch)
	require.Equal(t, base, info.StartCommit)
	writeTaskSession(t, taskDir)

	runGit(t, root, "checkout", "-b", "other")
	otherHead := commitFile(t, root, "other.txt", "other\n")
	require.NoError(t, os.RemoveAll(folder))
	require.NotEqual(t, base, otherHead)
	failSetup := config.Worktree{Setup: []string{"false"}}
	for range 2 {
		_, err := Ensure(ctx, Options{
			Root: root, Dir: taskDir, TaskID: "M9", Worktree: failSetup,
		})
		require.Error(t, err)
		info, ok, readErr := Read(taskDir)
		require.NoError(t, readErr)
		require.True(t, ok)
		assert.Equal(t, "main-cli", info.StartBranch)
		assert.Equal(t, base, info.StartCommit)
		assert.True(t, info.ReadyAt.IsZero())
	}

	folder, err = Ensure(ctx, Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	info, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "main-cli", info.StartBranch)
	assert.Equal(t, base, info.StartCommit)
	assert.False(t, info.ReadyAt.IsZero())
	assert.Equal(t, base, runGit(t, folder, "rev-parse", "HEAD"))
}

func TestEnsureStartsFreshWithoutSessions(t *testing.T) {
	root, taskDir, base := newProject(t, true)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := context.Background()
	_, err := Ensure(ctx, Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Setup: []string{"false"}},
	})
	require.Error(t, err)
	info, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "main-cli", info.StartBranch)
	assert.Equal(t, base, info.StartCommit)
	assert.True(t, info.ReadyAt.IsZero())

	runGit(t, root, "checkout", "-b", "other")
	otherHead := commitFile(t, root, "other.txt", "other\n")
	require.NotEqual(t, base, otherHead)
	folder, err := Ensure(ctx, Options{Root: root, Dir: taskDir, TaskID: "M9"})

	require.NoError(t, err)
	info, ok, err = Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "other", info.StartBranch)
	assert.Equal(t, otherHead, info.StartCommit)
	assert.False(t, info.ReadyAt.IsZero())
	assert.Equal(t, otherHead, runGit(t, folder, "rev-parse", "HEAD"))
}
