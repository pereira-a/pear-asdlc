package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// longTitle returns a title that is wider than a screen of 120 columns and ends
// with a word that only the complete title has.
func longTitle(end string) string {
	return strings.Repeat("word ", 40) + end
}

// titleOnlyPlan has rows that have only a title: nothing else to show when
// they are open.
func titleOnlyPlan(short string) string {
	return `---
task_id: M11
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
decisions_for_review: 0
phases: 0
steps: 0
---

# Plan: ` + longTitle("endheading") + `

## Notes

| ID | Note |
|----|------|
| N-1 | ` + longTitle("endnote") + ` |
| N-2 | ` + short + ` |

## Single

| Entry |
|-------|
| ` + longTitle("endsingle") + ` |

## Not planned

| Item | Reason |
|------|--------|
| ` + longTitle("enditem") + ` | |
`
}

// titleEnds are the last words of the titles of titleOnlyPlan. short is the
// last word of a title that fits at 120 columns and is cut at 80.
var titleEnds = []string{"endheading", "endnote", "endshort", "endsingle", "enditem"}

func titleOnlyScreen(t *testing.T, width int) *phaseScreen {
	t.Helper()
	short := strings.Repeat("word ", 14) + "endshort"
	page := pageFromContent(t, artifact.PhasePlan, titleOnlyPlan(short), "plan", pipeline.StateDone)
	s := newTestPhaseScreen(width, 40, overviewForPages("Cut titles", page), artifact.PhasePlan, false)
	for _, node := range allPhaseNodes(s.tree) {
		if node.section {
			s.open[node.key] = true
		}
	}
	return s
}

func layoutText(s *phaseScreen) string {
	var out []string
	for _, line := range s.currentLayout().lines {
		out = append(out, spansText(line.spans))
	}
	return strings.Join(out, "\n")
}

func resizePhase(s *phaseScreen, width int) {
	s.update(tea.WindowSizeMsg{Width: width, Height: 40})
}

// openRowWithEnter presses enter on the row whose title ends with end.
func openRowWithEnter(t *testing.T, s *phaseScreen, end string) {
	t.Helper()
	selectPhaseNode(t, s, func(n *phaseNode) bool { return !n.section && strings.HasSuffix(n.title, end) })
	require.Contains(t, keysText(s.keys()), "enter expand", end)
	s.handleKey(keyCode(tea.KeyEnter))
}

// endsAt returns the title ends whose rows are cut at width.
func endsAt(width int) []string {
	return slices.DeleteFunc(slices.Clone(titleEnds), func(end string) bool {
		return end == "endshort" && width == 120
	})
}

func assertAllText(t *testing.T, s *phaseScreen, ends []string) {
	t.Helper()
	text := layoutText(s)
	for _, end := range ends {
		assert.Contains(t, text, end, "at %d columns", s.width)
	}
}

func TestPhaseTitleOnlyRowsShowTheirCompleteText(t *testing.T) {
	for _, width := range []int{80, 120} {
		t.Run(strconv.Itoa(width)+" enter", func(t *testing.T) {
			s := titleOnlyScreen(t, width)
			for _, end := range endsAt(width) {
				require.NotContains(t, layoutText(s), end, "the title starts cut")
				openRowWithEnter(t, s, end)
				assert.Contains(t, layoutText(s), end)
			}
			resizePhase(s, 200-width)
			resizePhase(s, width)
			assertAllText(t, s, endsAt(width))
		})
		t.Run(strconv.Itoa(width)+" z", func(t *testing.T) {
			s := titleOnlyScreen(t, width)
			clear(s.open)
			s.handleKey(keyText('z'))
			for _, size := range []int{width, 200 - width, width} {
				resizePhase(s, size)
				assertAllText(t, s, titleEnds)
				assert.NotContains(t, layoutText(s), "…", "at %d columns", size)
			}
		})
	}
	t.Run("a row that fits opens after the terminal gets narrower", func(t *testing.T) {
		s := titleOnlyScreen(t, 120)
		require.Contains(t, layoutText(s), "endshort")
		resizePhase(s, 80)
		require.NotContains(t, layoutText(s), "endshort")
		openRowWithEnter(t, s, "endshort")
		assert.Contains(t, layoutText(s), "endshort")
	})
}

func TestProseKeepsATableRowWithAPipeInCode(t *testing.T) {
	text := "| Criterion | Proven by |\n" +
		"|-----------|-----------|\n" +
		"| `pear | cat` prints help, a \\| b stays | `TestRoot` |\n"
	lines := ansi.Strip(strings.Join(newProse(false).block(text, 80), "\n"))
	assert.Contains(t, lines, "pear | cat prints help, a | b stays")
	assert.Contains(t, lines, "TestRoot")
	assert.NotContains(t, lines, `\|`)
}

func TestProseLosesNoTableText(t *testing.T) {
	head := "| Aaa | Bbb |\n|---|---|\n"
	cases := map[string]string{
		"too many cells":   head + "| a || b | LOSTCELL |\n",
		"table in a list":  "- item\n\n  | Aaa | Bbb |\n  |---|---|\n  | `x|y` | LOSTCELL |\n",
		"table in a quote": "> | Aaa | Bbb |\n> |---|---|\n> | `x|y` | LOSTCELL |\n",
		"tilde fence cell": head + "| ~~~LOSTCELL | x |\n",
		"tick fence cell":  head + "| ```LOSTCELL | x |\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			lines := newProse(false).block(text, 80)
			assert.Contains(t, ansi.Strip(strings.Join(lines, "\n")), "LOSTCELL")
		})
	}
	for _, cell := range []string{"~~~LOSTCELL", "```LOSTCELL"} {
		t.Run("one cell "+cell, func(t *testing.T) {
			lines := newProse(false).cell(cell, 80)
			assert.Contains(t, ansi.Strip(strings.Join(lines, "\n")), "LOSTCELL")
		})
	}
}

func TestPhaseClosingATallItemKeepsTheCursorOnTheScreen(t *testing.T) {
	// A long reason, and enough rows below it to scroll after it is closed.
	var more strings.Builder
	for i := 8; i <= 40; i++ {
		fmt.Fprintf(&more, "| DR-%d | Decision %d | Proposal | Reason |\n", i, i)
	}
	content := strings.Replace(sevenDecisionsPlan(), "Reason 3 is here.", strings.Repeat("long ", 500), 1) + more.String()
	content = strings.Replace(content, "decisions_for_review: 7", "decisions_for_review: 40", 1)
	keys := map[string]tea.KeyPressMsg{"enter": keyCode(tea.KeyEnter), "h": keyText('h'), "z": keyText('z')}
	for name, closeKey := range keys {
		t.Run(name, func(t *testing.T) {
			page := pageFromContent(t, artifact.PhasePlan, content, "plan", pipeline.StateDone)
			s := newTestPhaseScreen(80, 24, overviewForPages("T", page), artifact.PhasePlan, false)
			selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
			if name == "z" {
				s.handleKey(keyText('z'))
			} else {
				s.handleKey(keyCode(tea.KeyEnter))
			}
			for range 25 {
				s.handleKey(keyText('j'))
			}
			require.Equal(t, "DR-3", s.currentRowNode().id)
			require.NotContains(t, phaseBody(s, 80, s.bodyHeight()), "DR-3", "the title is above the screen")
			s.handleKey(closeKey)
			assert.Contains(t, phaseBody(s, 80, s.bodyHeight()), "›")
		})
	}
}
