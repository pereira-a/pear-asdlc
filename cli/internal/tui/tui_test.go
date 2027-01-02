package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

const (
	enterAltScreen = "\x1b[?1049h"
	exitAltScreen  = "\x1b[?1049l"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func TestProgramFollowsDisk(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".agents", "work", "task-a")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	ingest := func(title string) string {
		return "---\ntask_id: task-a\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ntask_title: \"" + title + "\"\n---\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(ingest("Initial title")), 0o644))

	inReader, inWriter := io.Pipe()
	defer func() { _ = inReader.Close() }()
	defer func() { _ = inWriter.Close() }()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- Run(context.Background(), root, inReader, &out, tea.WithWindowSize(80, 24))
	}()
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "Initial title")
	}, 2*time.Second, 10*time.Millisecond)

	start := time.Now()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(ingest("Updated title")), 0o644))
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "Updated")
	}, 2*time.Second, 10*time.Millisecond)
	assert.Less(t, time.Since(start), 2*time.Second)

	_, err := io.WriteString(inWriter, "q")
	require.NoError(t, err)
	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit")
	}
}

func TestProgramRestoresTerminal(t *testing.T) {
	t.Run("after q", func(t *testing.T) {
		var out lockedBuffer
		err := Run(context.Background(), t.TempDir(), strings.NewReader("q"), &out, tea.WithWindowSize(80, 24))
		require.NoError(t, err)
		assertClosedFullScreen(t, out.String())
	})

	t.Run("after ctrl+c", func(t *testing.T) {
		var out lockedBuffer
		err := Run(context.Background(), t.TempDir(), strings.NewReader("\x03"), &out, tea.WithWindowSize(80, 24))
		require.NoError(t, err)
		assertClosedFullScreen(t, out.String())
	})

	t.Run("after a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		inReader, inWriter := io.Pipe()
		defer func() { _ = inReader.Close() }()
		defer func() { _ = inWriter.Close() }()
		var out lockedBuffer
		done := make(chan error, 1)
		go func() {
			done <- Run(ctx, t.TempDir(), inReader, &out, tea.WithWindowSize(80, 24))
		}()
		require.Eventually(t, func() bool {
			return strings.Contains(out.String(), enterAltScreen)
		}, 2*time.Second, 10*time.Millisecond)
		cancel()
		select {
		case err := <-done:
			require.Error(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("program did not stop after cancel")
		}
		assertClosedFullScreen(t, out.String())
	})

	t.Run("after a panic", func(t *testing.T) {
		root := t.TempDir()
		m := newRoot(context.Background(), root, app.NewTaskList(root), newStyles(false))
		screen := &panicScreen{}
		m.screens = append(m.screens, screen)
		var out lockedBuffer
		p := newProgram(m, nil, &out, tea.WithWindowSize(80, 24))
		done := make(chan error, 1)
		go func() {
			_, err := p.Run()
			done <- err
		}()
		require.Eventually(t, func() bool {
			return strings.Contains(out.String(), enterAltScreen)
		}, 2*time.Second, 10*time.Millisecond)
		p.Send(panicTrigger{})
		select {
		case err := <-done:
			require.Error(t, err)
			assert.True(t, errors.Is(err, tea.ErrProgramPanic), err)
		case <-time.After(5 * time.Second):
			t.Fatal("program did not stop after panic")
		}
		assertClosedFullScreen(t, out.String())
	})
}

func assertClosedFullScreen(t *testing.T, out string) {
	t.Helper()
	enter := strings.Index(out, enterAltScreen)
	exit := strings.LastIndex(out, exitAltScreen)
	require.GreaterOrEqual(t, enter, 0, "no alt screen enter in %q", out)
	require.GreaterOrEqual(t, exit, 0, "no alt screen exit in %q", out)
	assert.Greater(t, exit, enter)
}

type panicTrigger struct{}

type panicScreen struct {
	panicNow bool
}

func (p *panicScreen) update(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(panicTrigger); ok {
		p.panicNow = true
	}
	return nil
}
func (p *panicScreen) view(int, int) string {
	if p.panicNow {
		panic("boom")
	}
	return "stub"
}
func (*panicScreen) header(int) header   { return header{} }
func (*panicScreen) keys() []key.Binding { return nil }
func (*panicScreen) prompt() string      { return "" }
func (*panicScreen) typing() bool        { return false }

func runGitTui(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

func commitTuiFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content+"\n"), 0o644))
	runGitTui(t, dir, "add", name)
	runGitTui(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", content)
	return runGitTui(t, dir, "rev-parse", "HEAD")
}

func TestProgramShowsNewCommit(t *testing.T) {
	root := t.TempDir()
	runGitTui(t, root, "init", "-b", "main")
	base := commitTuiFile(t, root, "base.txt", "base")
	runGitTui(t, root, "checkout", "-b", "feat/task-one")
	tip := commitTuiFile(t, root, "change.txt", "change")
	dir := filepath.Join(root, ".agents", "work", "task-one")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	id := "task-one"
	writeFile := func(name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	writeFile("spec.md", "the spec\n")
	writeFile("ingest.md", fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nopen_questions: 0\nblocking_questions: 0\nassumptions: 0\ntask_title: \"Task task-one\"\n---\n", id))
	writeFile("research.md", fmt.Sprintf("---\ntask_id: %s\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n", id))
	writeFile("plan.md", fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: approved\ndecisions_for_review: 0\nphases: 0\nsteps: 0\n---\n", id))
	writeFile("implement.md", fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: %s\ncommits: []\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n", id, base))
	writeFile("verify.md", fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nblockers: 0\nnotes: 0\nverified_commit: %s\n---\n\n## Acceptance criteria\n\nNone.\n\n## Findings\n\nNone.\n", id, tip))

	inReader, inWriter := io.Pipe()
	defer func() { _ = inReader.Close() }()
	defer func() { _ = inWriter.Close() }()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- Run(context.Background(), root, inReader, &out, tea.WithWindowSize(120, 34))
	}()
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "Task task-one")
	}, 2*time.Second, 10*time.Millisecond)
	_, err := io.WriteString(inWriter, "\r")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "verify GO, needs your review")
	}, 2*time.Second, 10*time.Millisecond)

	start := time.Now()
	commitTuiFile(t, root, "later.txt", "later work")
	require.Eventually(t, func() bool {
		text := out.String()
		return strings.Contains(text, "later work") && strings.Contains(text, "1 unverified commit")
	}, 2*time.Second, 10*time.Millisecond)
	assert.Less(t, time.Since(start), 2*time.Second)

	_, err = io.WriteString(inWriter, "\x03")
	require.NoError(t, err)
	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit")
	}
}

func TestProgramOpensEditor(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
	specPath := filepath.Join(root, "specs", "task.md")
	require.NoError(t, os.WriteFile(specPath, []byte("old spec\n"), 0o644))
	dir := filepath.Join(root, ".agents", "work", "task-one")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(
		"---\ntask_id: task-one\nphase: ingest\nversion: 1\nsource: file:specs/task.md\nstatus: complete\ngate: pass\nopen_questions: 0\nblocking_questions: 0\nassumptions: 0\ntask_title: \"Task task-one\"\n---\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "spec.md"), []byte("old spec\n"), 0o644))

	bin := t.TempDir()
	nvim := filepath.Join(bin, "nvim")
	require.NoError(t, os.WriteFile(nvim, []byte("#!/bin/sh\nprintf 'new spec text\\n' > \"$1\"\n"), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	inReader, inWriter, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = inReader.Close() }()
	defer func() { _ = inWriter.Close() }()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- Run(context.Background(), root, inReader, &out, tea.WithWindowSize(80, 24))
	}()
	waitFor := func(text string) {
		t.Helper()
		require.Eventually(t, func() bool {
			return strings.Contains(out.String(), text)
		}, 3*time.Second, 10*time.Millisecond)
	}
	waitFor("Task task-one")
	_, err = io.WriteString(inWriter, "\r")
	require.NoError(t, err)
	waitFor("Ready. research is next.")
	_, err = io.WriteString(inWriter, strings.Repeat("j", 9)+"\r")
	require.NoError(t, err)
	waitFor("old spec")
	_, err = io.WriteString(inWriter, "o")
	require.NoError(t, err)
	waitFor("new spec text")

	_, err = io.WriteString(inWriter, "\x03")
	require.NoError(t, err)
	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit")
	}
}

func TestProgramOpensEditorInPhase(t *testing.T) {
	root := t.TempDir()
	runGitTui(t, root, "init", "-b", "main")
	commitTuiFile(t, root, "base.txt", "base")
	dir := filepath.Join(root, ".agents", "work", "task-one")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	plan := `---
task_id: task-one
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
decisions_for_review: 2
phases: 0
steps: 0
task_title: "Task task-one"
---

## Summary

Plan summary.

## Decisions for review

| ID | Decision | Proposal | Reason |
|----|----------|----------|--------|
| DR-1 | Decision one | Proposal one. | Reason one. |
| DR-2 | Decision two | Proposal two. | Reason two. |
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(
		"---\ntask_id: task-one\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nopen_questions: 0\nblocking_questions: 0\nassumptions: 0\ntask_title: \"Task task-one\"\n---\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "research.md"), []byte(
		"---\ntask_id: task-one\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte(plan), 0o644))

	bin := t.TempDir()
	nvim := filepath.Join(bin, "nvim")
	require.NoError(t, os.WriteFile(nvim, []byte("#!/bin/sh\nsed -i 's/Proposal one./Proposal changed by editor./' \"$1\"\n"), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	inReader, inWriter, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = inReader.Close() }()
	defer func() { _ = inWriter.Close() }()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- Run(context.Background(), root, inReader, &out, tea.WithWindowSize(120, 34))
	}()
	waitFor := func(text string) {
		t.Helper()
		require.Eventually(t, func() bool {
			return strings.Contains(out.String(), text)
		}, 4*time.Second, 10*time.Millisecond)
	}
	waitFor("Task task-one")
	_, err = io.WriteString(inWriter, "\r")
	require.NoError(t, err)
	waitFor("plan needs your review")
	_, err = io.WriteString(inWriter, "3")
	require.NoError(t, err)
	waitFor("Open decisions")
	_, err = io.WriteString(inWriter, "j\r")
	require.NoError(t, err)
	waitFor("Proposal one.")
	_, err = io.WriteString(inWriter, "o")
	require.NoError(t, err)
	waitFor("Proposal changed by editor.")

	_, err = io.WriteString(inWriter, "\x03")
	require.NoError(t, err)
	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit")
	}
}
