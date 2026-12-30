package command_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

func TestShowPrintsEachPhase(t *testing.T) {
	setupShowTaskRepo(t)
	phases := []struct {
		phase artifact.Phase
		field string
		value string
		group string
	}{
		{artifact.PhaseIngest, "blocking_questions", "0", "Acceptance criteria"},
		{artifact.PhaseResearch, "contradicted_assumptions", "0", "Constraints"},
		{artifact.PhasePlan, "review", "approved", "Approach"},
		{artifact.PhaseImplement, "branch", "feat/finished-task", "Gate"},
		{artifact.PhaseVerify, "verdict", "GO", "Acceptance criteria"},
		{artifact.PhasePR, "pr_url", "https://github.com/owner/repo/pull/42", "Title"},
	}

	for _, tc := range phases {
		t.Run(string(tc.phase), func(t *testing.T) {
			stdout, stderr, err := run(t, "show", "finished-task", string(tc.phase))

			require.NoError(t, err)
			assert.Empty(t, stderr)
			assert.Contains(t, stdout, "  "+string(tc.phase)+": done\n")
			fieldLine := regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(tc.field) +
				`\s+` + regexp.QuoteMeta(tc.value) + `$`)
			assert.Regexp(t, fieldLine, stdout)
			assert.Contains(t, stdout, "  "+tc.group+"\n")
			switch tc.phase {
			case artifact.PhasePlan, artifact.PhaseVerify, artifact.PhasePR:
				assertNoRawTableLine(t, stdout)
			}
			if tc.phase == artifact.PhaseVerify {
				assertFirstGateRow(t, stdout)
			}
			if tc.phase == artifact.PhaseResearch {
				assert.Contains(t, stdout, "The original text:")
				assert.Contains(t, stdout, "| Ingest ID | Status | Evidence |")
			}
		})
	}
}

func TestShowFullLeavesNothingOut(t *testing.T) {
	root, _ := setupShowTaskRepo(t)
	dir := filepath.Join(root, ".agents", "work", "finished-task")
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	phases := []artifact.Phase{
		artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan,
		artifact.PhaseImplement, artifact.PhaseVerify, artifact.PhasePR,
	}

	for _, phase := range phases {
		t.Run(string(phase), func(t *testing.T) {
			stdout, stderr, err := run(t, "show", "finished-task", string(phase), "--full")

			require.NoError(t, err)
			assert.Empty(t, stderr)
			doc := docs[phase]
			require.NotNil(t, doc)
			for _, field := range doc.Fields() {
				assert.Contains(t, stdout, field.Name)
				if field.Value != "" {
					assert.Contains(t, stdout, field.Value)
				}
			}
			for _, section := range doc.Sections() {
				title := section.Heading
				if title == "" {
					title = "Text"
				}
				assert.Contains(t, stdout, title)
				for _, word := range sectionWords(section.Text) {
					assert.Contains(t, stdout, word)
				}
			}
		})
	}
}

func TestShowReportsOutOfDatePhase(t *testing.T) {
	root, _ := setupShowTaskRepo(t)
	planPath := filepath.Join(root, ".agents", "work", "finished-task", "plan.md")
	data, err := os.ReadFile(planPath)
	require.NoError(t, err)
	updated := strings.Replace(string(data), "version: 1\n", "version: 2\n", 1)
	require.NotEqual(t, string(data), updated)
	require.NoError(t, os.WriteFile(planPath, []byte(updated), 0o644))

	stdout, stderr, err := run(t, "show", "finished-task", "implement")

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "Warning:")
	assert.Contains(t, stdout, "implement is out of date: implement.md is based on plan version 1, but plan.md is at version 2")
}

func TestShowReportsProblem(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T)
		args  []string
		wants []string
	}{
		{
			name: "missing artifact",
			setup: func(t *testing.T) {
				setupTaskRepo(t)
			},
			args:  []string{"show", "finished-task", "pr"},
			wants: []string{"pr.md", "does not exist"},
		},
		{
			name: "unknown value in gate",
			setup: func(t *testing.T) {
				root, _ := setupTaskRepo(t)
				editTaskFile(t, root, "ingest.md", "gate: pass", "gate: maybe")
			},
			args:  []string{"show", "finished-task", "ingest"},
			wants: []string{"ingest.md", "gate", "maybe"},
		},
		{
			name: "invalid data in another artifact",
			setup: func(t *testing.T) {
				root, _ := setupTaskRepo(t)
				editTaskFile(t, root, "research.md", "gate: pass", "gate: maybe")
			},
			args:  []string{"show", "finished-task", "ingest"},
			wants: []string{"research.md", "gate"},
		},
		{
			name: "unknown phase",
			setup: func(t *testing.T) {
				setupTaskRepo(t)
			},
			args:  []string{"show", "finished-task", "other"},
			wants: []string{"other", "unknown phase"},
		},
		{
			name: "task ID that leaves the work folder",
			setup: func(t *testing.T) {
				setupTaskRepo(t)
			},
			args:  []string{"show", "../other", "ingest"},
			wants: []string{"../other", "invalid task ID"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)

			stdout, stderr, err := run(t, tc.args...)

			require.Error(t, err)
			assert.Empty(t, stdout)
			for _, want := range tc.wants {
				assert.Contains(t, stderr, want)
			}
		})
	}
}

func TestShowOpensArtifact(t *testing.T) {
	t.Run("opens plan.md with nvim", func(t *testing.T) {
		root, _ := setupTaskRepo(t)
		bin, logPath := writeCommandEditor(t, "nvim", 0)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "")
		target := filepath.Join(root, ".agents", "work", "finished-task", "plan.md")

		stdout, stderr, err := run(t, "show", "finished-task", "plan", "--open-artifact")

		require.NoError(t, err)
		assert.Empty(t, stdout)
		assert.Empty(t, stderr)
		log := readEditorLog(t, logPath)
		assert.Equal(t, "nvim", log[0])
		assert.Equal(t, target, log[len(log)-1])
	})

	t.Run("opens plan.md with invalid data", func(t *testing.T) {
		root, _ := setupTaskRepo(t)
		editTaskFile(t, root, "plan.md", "review: approved", "review: maybe")
		bin, logPath := writeCommandEditor(t, "nvim", 0)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "")
		target := filepath.Join(root, ".agents", "work", "finished-task", "plan.md")

		stdout, stderr, err := run(t, "show", "finished-task", "plan", "--open-artifact")

		require.NoError(t, err)
		assert.Empty(t, stdout)
		assert.Empty(t, stderr)
		log := readEditorLog(t, logPath)
		assert.Equal(t, target, log[len(log)-1])
	})

	t.Run("no editor", func(t *testing.T) {
		setupTaskRepo(t)
		t.Setenv("PATH", "")
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "")

		stdout, stderr, err := run(t, "show", "finished-task", "plan", "--open-artifact")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "$VISUAL")
		assert.Contains(t, stderr, "$EDITOR")
	})

	t.Run("missing artifact starts no editor", func(t *testing.T) {
		setupTaskRepo(t)
		bin, logPath := writeCommandEditor(t, "nvim", 0)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		stdout, stderr, err := run(t, "show", "finished-task", "pr", "--open-artifact")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "pr.md")
		_, statErr := os.Stat(logPath)
		require.Error(t, statErr)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("full with open artifact", func(t *testing.T) {
		setupTaskRepo(t)
		bin, logPath := writeCommandEditor(t, "nvim", 0)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		stdout, stderr, err := run(t, "show", "finished-task", "plan", "--full", "--open-artifact")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, err.Error(), "full")
		assert.Contains(t, err.Error(), "open-artifact")
		_, statErr := os.Stat(logPath)
		require.Error(t, statErr)
		assert.True(t, os.IsNotExist(statErr))
		assert.NotEmpty(t, stderr)
	})
}

func TestShowChangesNothingOnDisk(t *testing.T) {
	root, _ := setupShowTaskRepo(t)
	bin, _ := writeCommandEditor(t, "nvim", 0)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	phases := []artifact.Phase{
		artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan,
		artifact.PhaseImplement, artifact.PhaseVerify, artifact.PhasePR,
	}
	modes := []struct {
		name string
		args []string
	}{
		{name: "plain", args: []string{"show", "finished-task"}},
		{name: "full", args: []string{"show", "finished-task"}},
		{name: "open", args: []string{"show", "finished-task"}},
	}

	for _, phase := range phases {
		for _, mode := range modes {
			t.Run(string(phase)+"/"+mode.name, func(t *testing.T) {
				args := append([]string{}, mode.args...)
				args = append(args, string(phase))
				switch mode.name {
				case "full":
					args = append(args, "--full")
				case "open":
					args = append(args, "--open-artifact")
				}
				before := snapshot(t, root)

				stdout, stderr, err := run(t, args...)

				require.NoError(t, err)
				assert.Empty(t, stderr)
				if mode.name == "open" {
					assert.Empty(t, stdout)
				} else {
					assert.NotEmpty(t, stdout)
				}
				after := snapshot(t, root)
				assert.Equal(t, before, after)
			})
		}
	}
}

func setupShowTaskRepo(t *testing.T) (root, commit string) {
	t.Helper()

	src, err := filepath.Abs(filepath.Join("..", "artifact", "testdata", "finished-task", "pr.md"))
	require.NoError(t, err)
	root, commit = setupTaskRepo(t)
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(
		filepath.Join(root, ".agents", "work", "finished-task", "pr.md"), data, 0o644))
	return root, commit
}

func editTaskFile(t *testing.T, root, name, old, new string) {
	t.Helper()

	path := filepath.Join(root, ".agents", "work", "finished-task", name)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	updated := strings.Replace(string(data), old, new, 1)
	require.NotEqual(t, string(data), updated, "edit of %s", name)
	require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))
}

func writeCommandEditor(t *testing.T, _ string, code int) (bin, logPath string) {
	t.Helper()

	const name = "nvim"
	bin = t.TempDir()
	logPath = filepath.Join(t.TempDir(), name+".log")
	script := fmt.Sprintf("#!/bin/sh\n{\n  printf '%%s\\n' %q\n  for arg in \"$@\"; do printf '%%s\\n' \"$arg\"; done\n} > %q\nexit %d\n",
		name, logPath, code)
	require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755))
	return bin, logPath
}

func readEditorLog(t *testing.T, path string) []string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func assertNoRawTableLine(t *testing.T, stdout string) {
	t.Helper()

	for line := range strings.SplitSeq(stdout, "\n") {
		if strings.HasPrefix(viewLineContent(line), "|") {
			t.Errorf("line with a raw table: %q", line)
		}
	}
}

func assertFirstGateRow(t *testing.T, stdout string) {
	t.Helper()

	first := ""
	for line := range strings.SplitSeq(stdout, "\n") {
		content := viewLineContent(line)
		if strings.Contains(content, "Check: Format") {
			first = content
			break
		}
	}
	assert.True(t, strings.HasPrefix(first, "- Check: Format; Command: ./gradlew ktlintCheck"), first)
}

func viewLineContent(line string) string {
	content := strings.TrimLeft(line, " ")
	content = strings.TrimPrefix(content, "┃ ")
	return content
}

func sectionWords(text string) []string {
	var words []string
	for _, block := range markdown.Blocks(text) {
		switch block.Kind {
		case markdown.KindTable:
			for _, column := range block.Columns {
				words = append(words, strings.Fields(markdown.Plain(column))...)
			}
			for _, row := range block.Rows {
				for _, cell := range row {
					words = append(words, strings.Fields(markdown.Plain(cell))...)
				}
			}
		case markdown.KindCode:
			words = append(words, strings.Fields(block.Text)...)
		default:
			words = append(words, strings.Fields(markdown.Plain(block.Text))...)
		}
	}
	return words
}
