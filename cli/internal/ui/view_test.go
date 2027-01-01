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

// styledLetters returns the escape codes that Lip Gloss emits for the needs title.
func styledLetters(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r == ' ' {
			b.WriteString("\x1b[33m \x1b[m")
			continue
		}
		b.WriteString("\x1b[1;4;33;4m" + string(r) + "\x1b[m")
	}
	return b.String()
}

func TestViewShowsTitleAndFieldsFirst(t *testing.T) {
	view := gateview.View{
		Title:    "plan: done",
		Warnings: []string{"research.md is out of date"},
		Fields: []gateview.Group{
			{
				Title: "Result",
				Entries: []gateview.Entry{{
					Fields: []gateview.Field{{Label: "version", Text: "1"}},
				}},
			},
			{
				Title: "Details",
				Entries: []gateview.Entry{{
					Fields: []gateview.Field{{Label: "model", Text: "test"}},
				}},
			},
		},
		Needs: []gateview.Group{{Title: "Open decisions", Agent: true}},
		More:  []gateview.Group{{Title: "Summary", Agent: true, Text: "The summary."}},
	}

	var out, errOut bytes.Buffer
	plain := New(&out, &errOut)
	plain.View(view)
	require.NoError(t, plain.Err())
	text := out.String()
	order := []string{
		"  plan: done\n",
		"  Warning: research.md is out of date\n",
		"  Result\n",
		"  Details\n",
		"▶ Open decisions\n",
		"  Summary\n",
	}
	last := -1
	for _, want := range order {
		assert.Contains(t, text, want)
		at := strings.Index(text, want)
		assert.Greater(t, at, last, want)
		last = at
	}
	assert.NotContains(t, text, "▶ plan: done")

	var termOut, termErr bytes.Buffer
	terminal := NewTerminal(&termOut, &termErr, func() (int, int, error) { return 80, 24, nil })
	terminal.View(view)
	require.NoError(t, terminal.Err())
	assert.Contains(t, termOut.String(), "  \x1b[1mplan: done\x1b[m\n")
}

func TestViewStylesTerminalOutput(t *testing.T) {
	view := gateview.View{
		Summary:  "review plan.md\nsecond line",
		Reason:   "plan.md waits for approval",
		Warnings: []string{`plan.md: field "steps" is 1`},
		Needs: []gateview.Group{
			{
				Title: "Open decisions",
				Agent: true,
				Entries: []gateview.Entry{{
					ID:   "AC-2 (removed)",
					Text: "Which format?",
					Fields: []gateview.Field{
						{Label: "Proposal", Text: "Plain text."},
					},
				}},
			},
			{
				Title:   "Not planned",
				Agent:   true,
				Problem: "plan.md: no table",
				Raw:     "| x |",
			},
		},
		More: []gateview.Group{{
			Title: "Summary",
			Agent: true,
			Entries: []gateview.Entry{{
				ID:   "P-1",
				Text: "Read the files",
				Fields: []gateview.Field{
					{Label: "Status", Text: "done"},
				},
			}},
		}},
		Artifact: "/project/.agents/work/task/plan.md",
	}

	var termOut, termErr bytes.Buffer
	terminal := NewTerminal(&termOut, &termErr, func() (int, int, error) { return 80, 24, nil })
	terminal.View(view)
	require.NoError(t, terminal.Err())

	const reset = "\x1b[m"
	cases := []struct {
		name  string
		lines []string
	}{
		{
			name: "title in Needs",
			lines: []string{
				"\x1b[33m▶ \x1b[m" + styledLetters("Open decisions"),
				"\x1b[33m▶ \x1b[m" + styledLetters("Not planned"),
			},
		},
		{
			name: "title in More",
			lines: []string{
				"  \x1b[1;36mSummary" + reset,
			},
		},
		{
			name: "warning",
			lines: []string{
				`  ` + "\x1b[1;33mWarning:" + reset + ` plan.md: field "steps" is 1`,
				"  \x1b[1;33mpear cannot read this section." + reset + " plan.md: no table",
			},
		},
		{
			name: "summary and labels",
			lines: []string{
				"\x1b[33m▶ \x1b[m\x1b[1mreview plan.md" + reset,
				"  \x1b[1msecond line" + reset,
				"  \x1b[1mReason:" + reset + " plan.md waits for approval",
				"  \x1b[1mArtifact:" + reset + " /project/.agents/work/task/plan.md",
			},
		},
		{
			name: "entry ID",
			lines: []string{
				"\x1b[35m  ┃ \x1b[m\x1b[1mAC-2 (removed)" + reset + "  Which format?",
				"\x1b[35m  ┃ \x1b[m\x1b[1mP-1" + reset + "  Read the files",
			},
		},
		{
			name: "field label",
			lines: []string{
				"\x1b[35m  ┃ \x1b[m" + strings.Repeat(" ", 16) + "\x1b[2mProposal" + reset + "  Plain text.",
				"\x1b[35m  ┃ \x1b[m" + strings.Repeat(" ", 5) + "\x1b[2mStatus" + reset + "  done",
			},
		},
	}
	termText := termOut.String()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, line := range tc.lines {
				assert.Contains(t, termText, line+"\n")
			}
		})
	}

	var plainOut, plainErr bytes.Buffer
	plain := New(&plainOut, &plainErr)
	plain.View(view)
	require.NoError(t, plain.Err())
	assert.NotContains(t, plainOut.String(), "\x1b")
}

func TestViewStacksLongFields(t *testing.T) {
	view := gateview.View{
		Summary: "review plan.md",
		Needs: []gateview.Group{{
			Title:      "Open decisions",
			Agent:      true,
			LongFields: true,
			Entries: []gateview.Entry{
				{
					ID:   "DR-1",
					Text: "Which format?",
					Fields: []gateview.Field{
						{Label: "Proposal", Text: "Accept the limitation for tmux. Add one step to the plan and keep the rest."},
						{Label: "Empty", Text: "   "},
						{Label: "Reason", Text: "It is readable."},
					},
				},
				{
					ID: "DR-2",
					Fields: []gateview.Field{
						{Label: "Proposal", Text: "Second decision."},
					},
				},
			},
		}},
	}

	t.Run("plain mode", func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := New(&out, &errOut)
		p.View(view)
		require.NoError(t, p.Err())
		expected := []string{
			"▶ review plan.md",
			"",
			"▶ Open decisions",
			"  ┃ DR-1  Which format?",
			"  ┃",
			"  ┃       Proposal",
			"  ┃       Accept the limitation for tmux. Add one step to the plan and keep the rest.",
			"  ┃",
			"  ┃       Reason",
			"  ┃       It is readable.",
			"  ┃",
			"  ┃ DR-2",
			"  ┃",
			"  ┃       Proposal",
			"  ┃       Second decision.",
		}
		assert.Equal(t, strings.Join(expected, "\n")+"\n\n", out.String())
	})

	t.Run("80 columns", func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := NewTerminal(&out, &errOut, func() (int, int, error) { return 80, 24, nil })
		p.View(view)
		require.NoError(t, p.Err())
		expected := []string{
			"▶ review plan.md",
			"",
			"▶ Open decisions",
			"  ┃ DR-1  Which format?",
			"  ┃",
			"  ┃       Proposal",
			"  ┃       Accept the limitation for tmux. Add one step to the plan and keep the",
			"  ┃       rest.",
			"  ┃",
			"  ┃       Reason",
			"  ┃       It is readable.",
			"  ┃",
			"  ┃ DR-2",
			"  ┃",
			"  ┃       Proposal",
			"  ┃       Second decision.",
		}
		assert.Equal(t, strings.Join(expected, "\n")+"\n\n", ansi.Strip(out.String()))
	})

	t.Run("20 columns", func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := NewTerminal(&out, &errOut, func() (int, int, error) { return 20, 24, nil })
		p.View(view)
		require.NoError(t, p.Err())
		expected := []string{
			"▶ review plan.md",
			"",
			"▶ Open decisions",
			"  ┃ DR-1",
			"  ┃   Which format?",
			"  ┃",
			"  ┃   Proposal",
			"  ┃   Accept the",
			"  ┃   limitation",
			"  ┃   for tmux. Add",
			"  ┃   one step to",
			"  ┃   the plan and",
			"  ┃   keep the",
			"  ┃   rest.",
			"  ┃",
			"  ┃   Reason",
			"  ┃   It is",
			"  ┃   readable.",
			"  ┃",
			"  ┃ DR-2",
			"  ┃",
			"  ┃   Proposal",
			"  ┃   Second",
			"  ┃   decision.",
		}
		assert.Equal(t, strings.Join(expected, "\n")+"\n\n", ansi.Strip(out.String()))
	})
}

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
		p.View(view)
		require.NoError(t, p.Err())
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
		p.View(view)
		require.NoError(t, p.Err())
		plain := ansi.Strip(out.String())
		for line := range strings.SplitSeq(plain, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 20, line)
		}
		assert.Equal(t, 80, strings.Count(plain, "alpha"))
		assert.Equal(t, 80, strings.Count(plain, "beta"))
		assert.Contains(t, plain, "START")
		assert.Contains(t, plain, "FIELD")
	})
}

func TestViewShowsColumnsOfTableWithoutRows(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{name: "one column with a colon", text: "Title\n:--\n", want: "  ┃ Title\n"},
		{name: "two columns", text: "| A | B |\n|---|---|\n", want: "  ┃ A; B\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := gateview.View{
				More: []gateview.Group{{Title: "Summary", Agent: true, Text: tc.text}},
			}
			var out, errOut bytes.Buffer
			p := New(&out, &errOut)
			p.View(view)
			require.NoError(t, p.Err())
			assert.Contains(t, out.String(), tc.want)
		})
	}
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
				p.View(view)
				require.NoError(t, p.Err())
				hasRaw := viewHasRaw(view)
				rawFound := false
				for line := range strings.SplitSeq(out.String(), "\n") {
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
				plain.View(view)
				require.NoError(t, plain.Err())

				var termOut, termErr bytes.Buffer
				terminal := NewTerminal(&termOut, &termErr, func() (int, int, error) { return 80, 24, nil })
				terminal.View(view)
				require.NoError(t, terminal.Err())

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
	if after, ok := strings.CutPrefix(line, "  ┃ "); ok {
		return after
	}
	if after, ok := strings.CutPrefix(line, "    "); ok {
		return after
	}
	return strings.TrimLeft(line, " ")
}

func viewWords(text string) []string {
	text = ansi.Strip(text)
	text = strings.ReplaceAll(text, "▶", " ")
	text = strings.ReplaceAll(text, "┃", " ")
	return strings.Fields(text)
}
