package ui

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func TestViewAlignsLongItem(t *testing.T) {
	longText := "START " + strings.Repeat("alpha ", 80) + "END"
	longField := "FIELD " + strings.Repeat("beta ", 80) + "END"
	view := gateview.View{
		Summary: "review plan.md",
		Reason:  "plan.md waits for approval",
		Needs: []gateview.Group{{
			Title: "Blockers",
			Agent: true,
			Entries: []gateview.Entry{{
				ID:   "AC-7",
				Text: longText,
				Fields: []gateview.Field{
					{Label: "Evidence", Text: longField},
				},
			}},
		}},
		Artifact: "/project/.agents/work/ran-task/plan.md",
	}

	t.Run("80 columns", func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := NewTerminal(&out, &errOut, func() (int, int, error) { return 80, 24, nil })
		require.NoError(t, p.View(view))
		plain := ansi.Strip(out.String())
		lines := strings.Split(plain, "\n")
		for _, line := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(line), 80, line)
		}
		assert.Equal(t, 80, strings.Count(plain, "alpha"))
		assert.Equal(t, 80, strings.Count(plain, "beta"))
		assert.Contains(t, plain, "START")
		assert.Contains(t, plain, "END")
		assert.Contains(t, plain, "FIELD")

		textPrefix := "  ┃ AC-7  "
		textCont := "  ┃       "
		fieldPrefix := "  ┃       Evidence  "
		fieldCont := "  ┃ " + strings.Repeat(" ", 16)
		foundText, foundField := false, false
		for _, line := range lines {
			if strings.Contains(line, "START") {
				assert.True(t, strings.HasPrefix(line, textPrefix), line)
				foundText = true
			} else if strings.Contains(line, "alpha") {
				assert.True(t, strings.HasPrefix(line, textCont), line)
			}
			if strings.Contains(line, "FIELD") {
				assert.True(t, strings.HasPrefix(line, fieldPrefix), line)
				foundField = true
			} else if strings.Contains(line, "beta") {
				assert.True(t, strings.HasPrefix(line, fieldCont), line)
			}
		}
		assert.True(t, foundText)
		assert.True(t, foundField)
	})

	t.Run("20 columns", func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := NewTerminal(&out, &errOut, func() (int, int, error) { return 20, 24, nil })
		require.NoError(t, p.View(view))
		plain := ansi.Strip(out.String())
		for _, line := range strings.Split(plain, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 20, line)
		}
		assert.Equal(t, 80, strings.Count(plain, "alpha"))
		assert.Equal(t, 80, strings.Count(plain, "beta"))
		assert.Contains(t, plain, "START")
		assert.Contains(t, plain, "FIELD")
	})
}

func TestViewShowsNoMarkdownTable(t *testing.T) {
	fixtures := []string{"ran-task", "failed-task"}
	gates := []pipeline.GateKind{
		pipeline.GateQuestions, pipeline.GatePlanReview, pipeline.GateFailed,
		pipeline.GateNoGo, pipeline.GateRepeatedNoGo, pipeline.GateBranchMissing,
		pipeline.GateFinalReview, pipeline.GatePRFailed,
	}
	for _, fixture := range fixtures {
		for _, gate := range gates {
			t.Run(fixture+"/"+string(gate), func(t *testing.T) {
				view := fixtureView(t, fixture, gate)
				var out, errOut bytes.Buffer
				p := New(&out, &errOut)
				require.NoError(t, p.View(view))
				hasRaw := viewHasRaw(view)
				rawFound := false
				for _, line := range strings.Split(out.String(), "\n") {
					content := lineContent(line)
					if !strings.HasPrefix(content, "|") {
						continue
					}
					assert.True(t, hasRaw, "line with a raw table: %q", line)
					rawFound = true
				}
				if !hasRaw {
					assert.False(t, rawFound)
				}
			})
		}
	}
}

func TestViewHasSameContentInPlainMode(t *testing.T) {
	fixtures := []string{"ran-task", "failed-task"}
	gates := []pipeline.GateKind{
		pipeline.GateQuestions, pipeline.GatePlanReview, pipeline.GateFailed,
		pipeline.GateNoGo, pipeline.GateRepeatedNoGo, pipeline.GateBranchMissing,
		pipeline.GateFinalReview, pipeline.GatePRFailed,
	}
	for _, fixture := range fixtures {
		for _, gate := range gates {
			t.Run(fixture+"/"+string(gate), func(t *testing.T) {
				view := fixtureView(t, fixture, gate)
				var plainOut, plainErr bytes.Buffer
				plain := New(&plainOut, &plainErr)
				require.NoError(t, plain.View(view))

				var termOut, termErr bytes.Buffer
				terminal := NewTerminal(&termOut, &termErr, func() (int, int, error) { return 80, 24, nil })
				require.NoError(t, terminal.View(view))

				assert.NotContains(t, plainOut.String(), "\x1b")
				assert.NotContains(t, plainOut.String(), "\r")
				assert.Equal(t, viewWords(plainOut.String()), viewWords(termOut.String()))
			})
		}
	}
}

func fixtureView(t *testing.T, fixture string, gate pipeline.GateKind) gateview.View {
	t.Helper()

	dir := filepath.Join("..", "artifact", "testdata", fixture)
	task, err := artifact.Load(dir)
	require.NoError(t, err)
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	phase := artifact.PhasePlan
	switch gate {
	case pipeline.GateQuestions:
		phase = artifact.PhaseIngest
	case pipeline.GatePlanReview, pipeline.GateNoGo:
		phase = artifact.PhasePlan
	case pipeline.GateFailed:
		phase = artifact.PhaseImplement
	case pipeline.GateRepeatedNoGo, pipeline.GateBranchMissing:
		phase = artifact.PhaseVerify
	case pipeline.GateFinalReview, pipeline.GatePRFailed:
		phase = artifact.PhasePR
	}
	return gateview.Build(gateview.Input{
		Dir: dir, Task: task, Documents: docs,
		Action: pipeline.Action{
			Kind: pipeline.ActionAsk, Phase: phase, Gate: gate,
			Summary: "review the change", Reason: "the gate needs the user",
		},
		Commits: []gateview.Commit{
			{Hash: "aaaaaaa1111111", Subject: "one", Author: "agent", Verified: true},
			{Hash: "bbbbbbb2222222", Subject: "two", Author: "you", Verified: false},
		},
	})
}

func viewHasRaw(view gateview.View) bool {
	groups := append(append([]gateview.Group{}, view.Needs...), view.More...)
	for _, g := range groups {
		if g.Raw != "" {
			return true
		}
	}
	return false
}

func lineContent(line string) string {
	if strings.HasPrefix(line, "  ┃ ") {
		return strings.TrimPrefix(line, "  ┃ ")
	}
	if strings.HasPrefix(line, "    ") {
		return strings.TrimPrefix(line, "    ")
	}
	return strings.TrimLeft(line, " ")
}

func viewWords(text string) []string {
	text = ansi.Strip(text)
	text = strings.ReplaceAll(text, "▶", " ")
	text = strings.ReplaceAll(text, "┃", " ")
	return strings.Fields(text)
}
