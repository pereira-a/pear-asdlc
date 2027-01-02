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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/git"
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
