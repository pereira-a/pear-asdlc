package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// sidebarWidth is the width of the sidebar before the separator.
const sidebarWidth = 26

// sidebarLines returns the lines of the sidebar of the overview.
func (m *overviewScreen) sidebarLines() []string {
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
	lines = append(lines, blankSidebar(), m.styles.cursorRow.Render(padVisible(" 0 Overview")))
	if ov.Broken != "" {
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
		row := " " + strconv.Itoa(i+1) + " " + symbolStyle.Render(symbol) + " " +
			padCell(cleanText(string(phase.Phase)), 15) +
			padLeftCell(version, 4) + "  "
		lines = append(lines, padVisible(row))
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
