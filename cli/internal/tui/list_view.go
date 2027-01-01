package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// renderLines returns the display lines of the list and the line of the cursor.
func (m *listScreen) renderLines(width int) ([]string, int) {
	var lines []string
	cursorLine := -1
	for i, group := range m.groups() {
		if i > 0 {
			lines = append(lines, "")
		}
		if group.group == app.GroupDone {
			selected := m.onDoneHeading()
			if selected {
				cursorLine = len(lines)
			}
			lines = append(lines, m.renderDoneHeading(group.count, group.open, selected))
		} else {
			lines = append(lines, m.renderHeading(group.group, group.count))
		}
		for _, task := range group.tasks {
			selected := m.cursorID == task.ID
			if selected {
				cursorLine = len(lines)
			}
			lines = append(lines, m.renderTask(task, selected, width))
		}
	}
	return lines, cursorLine
}

// renderHeading returns the line of a group other than Done.
func (m *listScreen) renderHeading(group app.TaskGroup, count int) string {
	style := m.styles.heading(string(group))
	return " " + style.Render(string(group)) + "  " + m.styles.count.Render(strconv.Itoa(count))
}

// renderDoneHeading returns the line of the heading Done.
func (m *listScreen) renderDoneHeading(count int, open, selected bool) string {
	marker := " "
	markerStyle := lipgloss.NewStyle()
	if selected {
		marker = "›"
		markerStyle = m.styles.cursor
	}
	symbol := "▸"
	if open {
		symbol = "▾"
	}
	heading := m.styles.heading(string(app.GroupDone))
	line := m.styles.selected(markerStyle, selected).Render(marker)
	line += m.styles.selected(heading, selected).Render(symbol)
	line += m.styles.selected(heading, selected).Render(" " + string(app.GroupDone))
	line += m.styles.selected(m.styles.count, selected).Render("  " + strconv.Itoa(count))
	return line
}

// renderTask returns one task row.
func (m *listScreen) renderTask(task app.TaskSummary, selected bool, width int) string {
	plain := lipgloss.NewStyle()
	markerText := " "
	markerStyle := plain
	if selected {
		markerText = "›"
		markerStyle = m.styles.cursor
	}
	var b strings.Builder
	b.WriteString(m.styles.selected(markerStyle, selected).Render(markerText))
	b.WriteString(m.seg(plain, "  ", selected))
	b.WriteString(m.seg(m.styles.id, padCell(ui.Clean(task.ID), 17), selected))
	b.WriteString(m.seg(plain, " ", selected))
	titleWidth := max(width-55, 1)
	if width >= 110 {
		titleWidth = 36
	}
	b.WriteString(m.seg(plain, padCell(ui.Clean(task.Title), titleWidth), selected))
	if width >= 110 {
		b.WriteString(m.seg(plain, "  ", selected))
		b.WriteString(m.renderSymbols(task, selected))
		b.WriteString(m.seg(plain, "  ", selected))
	}
	needWidth := max(width-79, 1)
	if width < 110 {
		b.WriteString(m.seg(plain, " ", selected))
		needStart := 21 + titleWidth + 1
		needWidth = max(width-6-needStart-1, 1)
	}
	b.WriteString(m.seg(m.needStyle(task), padCell(task.Need, needWidth), selected))
	b.WriteString(m.seg(plain, " ", selected))
	age := formatAge(m.now.Sub(task.Changed))
	b.WriteString(m.seg(m.styles.time, padLeftCell(age, 4), selected))
	return b.String()
}

// seg renders one segment of a row with the cursor row style when selected.
func (m *listScreen) seg(base lipgloss.Style, text string, selected bool) string {
	return m.styles.selected(base, selected).Render(text)
}

// needStyle returns the style of the need text of a task.
func (m *listScreen) needStyle(task app.TaskSummary) lipgloss.Style {
	switch task.Group {
	case app.GroupFailed:
		return m.styles.needRed
	case app.GroupNeedsYou:
		if hasFailedPhase(task) {
			return m.styles.needRed
		}
		return m.styles.needYellow
	default:
		return m.styles.needFaint
	}
}

// hasFailedPhase reports whether a phase of the task has the state failed.
func hasFailedPhase(task app.TaskSummary) bool {
	for _, phase := range task.Phases {
		if phase.State == pipeline.StateFailed {
			return true
		}
	}
	return false
}

// renderSymbols returns the six phase symbol slots of a task.
func (m *listScreen) renderSymbols(task app.TaskSummary, selected bool) string {
	slots := make([]string, len(artifact.Phases()))
	if task.Phases == nil {
		if i := phaseIndex(task.Phase); i >= 0 {
			slots[i] = m.styles.selected(m.styles.symRed, selected).Render("✗")
		}
	} else {
		m.fillSymbols(slots, task, selected)
	}
	plain := lipgloss.NewStyle()
	space := m.styles.selected(plain, selected).Render(" ")
	parts := make([]string, len(slots))
	for i, slot := range slots {
		if slot == "" {
			slot = space
		}
		parts[i] = slot
	}
	return strings.Join(parts, space)
}

// fillSymbols writes the symbol of each phase into its slot.
func (m *listScreen) fillSymbols(slots []string, task app.TaskSummary, selected bool) {
	for i := range min(len(slots), len(task.Phases)) {
		state := displayState(task, task.Phases[i])
		symbol, style := m.symbolFor(state)
		if symbol != "" {
			slots[i] = m.styles.selected(style, selected).Render(symbol)
		}
	}
}

// displayState returns the state shown for one phase of a task.
func displayState(task app.TaskSummary, phase pipeline.PhaseStatus) pipeline.State {
	if phase.Phase == artifact.PhaseVerify &&
		(task.Gate == pipeline.GateFinalReview || task.Gate == pipeline.GateBranchMissing) {
		return pipeline.StateNeedsReview
	}
	return phase.State
}

// symbolFor returns the symbol and the style of a phase state.
func (m *listScreen) symbolFor(state pipeline.State) (string, lipgloss.Style) {
	switch state {
	case pipeline.StateDone, pipeline.StateApproved:
		return "✓", lipgloss.NewStyle()
	case pipeline.StateNeedsReview, pipeline.StateBlocked:
		return "◆", m.styles.symYellow
	case pipeline.StateFailed:
		return "✗", m.styles.symRed
	case pipeline.StateOutOfDate, pipeline.StateInProgress:
		return "↻", m.styles.symFaint
	case pipeline.StateNotStarted:
		return "○", m.styles.symFaint
	case pipeline.StateSkipped:
		return "–", m.styles.symFaint
	default:
		return "", lipgloss.NewStyle()
	}
}

// phaseIndex returns the index of a phase in the phase order, or -1.
func phaseIndex(phase artifact.Phase) int {
	for i, p := range artifact.Phases() {
		if p == phase {
			return i
		}
	}
	return -1
}

// padLeftCell cuts or pads text on the left to exactly width cells.
func padLeftCell(text string, width int) string {
	text = truncateCell(text, width)
	pad := width - ansi.StringWidth(text)
	if pad <= 0 {
		return text
	}
	return strings.Repeat(" ", pad) + text
}
