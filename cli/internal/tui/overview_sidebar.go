package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// sidebarWidth is the width of the sidebar before the separator.
const sidebarWidth = 26

// sidebarLines returns the lines of the sidebar of the overview or a phase.
func (m *overviewScreen) sidebarLines(selected string) []string {
	ov := m.ov
	id := ov.ID
	if id == "" {
		id = m.id
	}
	lines := []string{
		padVisible(" " + m.styles.id.Render(cleanText(id))),
	}
	titleWidth := 23
	titleLines := ui.WrapWords(cleanText(ov.Title), titleWidth)
	if len(titleLines) > 3 {
		titleLines = titleLines[:3]
		titleLines[2] = truncateCell(titleLines[2]+"…", titleWidth)
	}
	for _, line := range titleLines {
		if line == "" {
			continue
		}
		lines = append(lines, padVisible(" "+m.styles.sidebarFaint.Render(line)))
	}
	overview := m.sidebarRow(" 0 Overview", selected == overviewSelected)
	lines = append(lines, blankSidebar(), overview)
	if ov.Broken != "" {
		if selected == overviewSelected {
			return lines
		}
		lines = append(lines, blankSidebar())
		lines = append(lines, m.brokenSidebarRows(selected)...)
		return lines
	}
	lines = append(lines, blankSidebar())
	for i, phase := range ov.Phases {
		state := displayState(ov.Gate, phase.Phase, phase.State)
		symbol, symbolStyle := m.styles.symbolFor(state)
		version := ""
		if phase.Version > 0 {
			version = "v" + strconv.Itoa(phase.Version)
		}
		number := " " + strconv.Itoa(i+1) + " "
		rest := " " + padCell(cleanText(string(phase.Phase)), 15) + padLeftCell(version, 4) + "  "
		chosen := selected == string(phase.Phase)
		// Each part has its own style, so that the color of the symbol does
		// not end the background of the selected row.
		lines = append(lines, padVisible(m.phaseSegment(number, chosen)+
			m.styles.selected(symbolStyle, chosen).Render(symbol)+
			m.phaseSegment(rest, chosen)))
	}
	lines = append(lines, blankSidebar())
	commits := "none"
	if ov.Changes.Commits > 0 {
		commits = strconv.Itoa(ov.Changes.Commits)
	}
	files := "none"
	if ov.Changes.Size.Files > 0 {
		files = countNoun(ov.Changes.Size.Files, "file")
	}
	lines = append(lines,
		padVisible(m.styles.sidebarFaint.Render(sidebarValue(" c Commits", commits))),
		padVisible(m.styles.sidebarFaint.Render(sidebarValue(" d Full diff", files))),
	)
	return lines
}

// sidebarRow returns one sidebar row, highlighted when selected.
func (m *overviewScreen) sidebarRow(row string, selected bool) string {
	return m.phaseSegment(padVisible(row), selected)
}

// brokenSidebarRows returns the six phase names of a broken task.
func (m *overviewScreen) brokenSidebarRows(selected string) []string {
	var rows []string
	for i, page := range m.ov.Pages {
		symbol := " "
		if page.Problem != "" {
			symbol = "✗"
		}
		version := ""
		if page.Version > 0 {
			version = "v" + strconv.Itoa(page.Version)
		}
		row := " " + strconv.Itoa(i+1) + " " + symbol + " " +
			padCell(cleanText(string(page.Phase)), 15) +
			padLeftCell(version, 4) + "  "
		rows = append(rows, m.sidebarRow(row, selected == string(page.Phase)))
	}
	return rows
}

// phaseLine returns the one-line sidebar of the header.
func (m *overviewScreen) phaseLine(selected string) string {
	ov := m.ov
	if ov.Broken != "" {
		if selected == overviewSelected {
			return ""
		}
		var b strings.Builder
		b.WriteString(m.phaseSegment(" 0 task", selected == overviewSelected))
		b.WriteString("  ")
		for i, page := range ov.Pages {
			if i > 0 {
				b.WriteString(" ")
			}
			symbol := " "
			if page.Problem != "" {
				symbol = "✗"
			}
			text := strconv.Itoa(i+1) + symbol + cleanText(string(page.Phase))
			b.WriteString(m.phaseSegment(text, selected == string(page.Phase)))
		}
		return b.String()
	}
	if len(ov.Phases) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(m.phaseSegment(" 0 task", selected == overviewSelected))
	b.WriteString("  ")
	for i, phase := range ov.Phases {
		if i > 0 {
			b.WriteString(" ")
		}
		state := displayState(ov.Gate, phase.Phase, phase.State)
		symbol, symbolStyle := m.styles.symbolFor(state)
		if symbol == "" {
			symbol = " "
		}
		chosen := selected == string(phase.Phase)
		b.WriteString(m.phaseSegment(strconv.Itoa(i+1), chosen))
		b.WriteString(m.styles.selected(symbolStyle, chosen).Render(symbol))
		b.WriteString(m.phaseSegment(cleanText(string(phase.Phase)), chosen))
	}
	return b.String()
}

// phaseSegment styles one part of the one-line sidebar when selected.
func (m *overviewScreen) phaseSegment(text string, selected bool) string {
	if selected {
		return m.styles.cursorRow.Render(text)
	}
	return text
}

// blankSidebar returns an empty sidebar line.
func blankSidebar() string { return "" }

// sidebarValue returns a sidebar row with the value right aligned to cell 24.
func sidebarValue(prefix, value string) string {
	width := max(24-ansi.StringWidth(prefix), 1)
	return prefix + padLeftCell(cleanText(value), width) + "  "
}

// padVisible pads text with spaces to the sidebar width without cutting it.
func padVisible(text string) string {
	pad := sidebarWidth - ansi.StringWidth(text)
	if pad <= 0 {
		return text
	}
	return text + strings.Repeat(" ", pad)
}
