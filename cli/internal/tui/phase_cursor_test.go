package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// highlighted returns the text of the lines that have the background of the
// cursor row.
func highlighted(s *phaseScreen) []string {
	var out []string
	for line := range strings.SplitSeq(s.view(80, s.bodyHeight()), "\n") {
		if strings.Contains(line, "100m") {
			out = append(out, strings.Join(strings.Fields(strings.ReplaceAll(ansi.Strip(line), "┃", "")), " "))
		}
	}
	return out
}

func TestPhaseCursorHighlightsOnlyTheHeaderOfAnOpenRow(t *testing.T) {
	long := strings.Repeat("word ", 20) + "end"
	content := strings.Replace(planFiveDecisions(), "What does pear show for a table without rows? (Q-2)", long, 1)
	content = strings.Replace(content, "## Phases and steps", "## Approach\n\nApproach text.\n\n## Phases and steps", 1)
	page := pageFromContent(t, artifact.PhasePlan, content, "plan", pipeline.StateDone)
	open := func(match func(*phaseNode) bool) *phaseScreen {
		s := newTestPhaseScreen(80, 60, overviewForPages("T", page), artifact.PhasePlan, true)
		selectPhaseNode(t, s, match)
		return s
	}

	t.Run("item with a title on two lines", func(t *testing.T) {
		s := open(func(n *phaseNode) bool { return n.id == "DR-1" })
		s.handleKey(keyCode(tea.KeyEnter))
		lines := highlighted(s)
		assert.Len(t, lines, 2, lines)
		assert.Contains(t, strings.Join(lines, " "), "DR-1")
		assert.Contains(t, strings.Join(lines, " "), "end")
		assert.NotContains(t, strings.Join(lines, " "), "Proposal")
	})

	t.Run("section", func(t *testing.T) {
		s := open(func(n *phaseNode) bool { return n.title == "Approach" })
		s.handleKey(keyCode(tea.KeyEnter))
		assert.Equal(t, []string{"›▾ Approach"}, highlighted(s))
	})
}
