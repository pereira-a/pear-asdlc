package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// ovRow is one cursorable row of the overview.
type ovRow struct {
	id    string
	enter string
	open  string
	phase artifact.Phase
	item  string
}

// ovSpan is one styled text part of a line.
type ovSpan struct {
	text  string
	style lipgloss.Style
}

// ovLine is one display line of the overview.
type ovLine struct {
	spans  []ovSpan
	row    int
	first  bool
	search bool
	// head marks a line of the header of a row. The phase screen highlights
	// only these lines of the cursor row, not the content of an open row.
	head bool
}

// ovBuilder collects the lines and rows of the overview.
type ovBuilder struct {
	rows  []ovRow
	lines []ovLine
}

// addNonRow adds a line that the cursor does not visit.
func (b *ovBuilder) addNonRow(spans ...ovSpan) {
	b.lines = append(b.lines, ovLine{spans: spans, row: -1})
}

// addRow adds a cursorable row with its lines.
func (b *ovBuilder) addRow(row ovRow, rowLines [][]ovSpan) {
	index := len(b.rows)
	b.rows = append(b.rows, row)
	for i, spans := range rowLines {
		b.lines = append(b.lines, ovLine{spans: spans, row: index, first: i == 0})
	}
}

// plain returns a span without a style.
func plain(text string) ovSpan { return ovSpan{text: text, style: lipgloss.NewStyle()} }

// styled returns a span with a style.
func styled(text string, st lipgloss.Style) ovSpan { return ovSpan{text: text, style: st} }

// buildRows builds the display lines and cursorable rows of the overview.
func (m *overviewScreen) buildRows(contentWidth int) ([]ovLine, []ovRow) {
	if !m.hasOv && m.lastErr == nil {
		return nil, nil
	}
	limit := min(100, max(contentWidth-4, 1))
	b := &ovBuilder{}
	if m.lastErr != nil {
		b.addNonRow(styled(" ✗ "+cleanText(m.lastErr.Error()), m.styles.errorStyle))
	}
	if m.ov.Broken != "" {
		brokenPhase, _ := artifact.ParsePhase(strings.TrimSuffix(m.ov.Broken, ".md"))
		b.addRow(ovRow{id: "state", enter: actionPhase, open: "broken", phase: brokenPhase}, m.stateLines(limit))
		b.addNonRow()
		b.addRow(ovRow{id: actionSpec, enter: actionSpec, open: actionSpec}, [][]ovSpan{m.specSpans()})
		return b.lines, b.rows
	}
	m.addTopRows(b, limit)
	if len(m.ov.Needs) > 0 {
		m.addNeeds(b, limit)
	}
	if len(m.ov.Phases) > 0 {
		b.addNonRow()
		b.addNonRow(plain(" Phases"))
		for _, phase := range m.ov.Phases {
			b.addRow(ovRow{
				id: "phase:" + string(phase.Phase), enter: actionPhase, phase: phase.Phase,
			}, m.phaseLines(phase, limit))
		}
	}
	m.addChanges(b, limit)
	if m.ov.Worktree.Path != "" {
		m.addWorktree(b, contentWidth)
	}
	b.addNonRow()
	b.addRow(ovRow{id: actionSpec, enter: actionSpec, open: actionSpec}, [][]ovSpan{m.specSpans()})
	if m.ov.NotCompared != "" {
		lines := wrapRowLines("  Not compared: ", cleanText(m.ov.NotCompared), m.styles.needYellow, limit)
		b.addRow(ovRow{id: "notcompared"}, lines)
	}
	return b.lines, b.rows
}

// addTopRows adds the rows from the state to the choices.
func (m *overviewScreen) addTopRows(b *ovBuilder, limit int) {
	stateRow := ovRow{id: "state"}
	if m.ov.Current != "" {
		stateRow.enter = actionPhase
		stateRow.phase = m.ov.Current
	}
	b.addRow(stateRow, m.stateLines(limit))
	if m.ov.Log != "" {
		b.addRow(ovRow{id: "log"}, wrapRowLines("  Log  ", cleanText(m.ov.Log), lipgloss.NewStyle(), limit))
	}
	if m.ov.Interrupted {
		b.addRow(ovRow{id: "interrupted"}, wrapRowLines("  ", "The last session was interrupted.", lipgloss.NewStyle(), limit))
	}
	if m.ov.Detail != "" {
		b.addRow(ovRow{id: "detail"}, wrapRowLines("  ", cleanText(m.ov.Detail), lipgloss.NewStyle(), limit))
	}
	if m.ov.Notice != "" {
		b.addNonRow()
		b.addRow(ovRow{id: "notice"}, wrapRowLines("  ", cleanText(m.ov.Notice), m.styles.needYellow, limit))
	}
	if m.ov.Link != "" {
		b.addNonRow()
		b.addRow(ovRow{id: actionLink, enter: actionLink}, wrapRowLines("  ", cleanText(m.ov.Link), lipgloss.NewStyle(), limit))
	}
	if len(m.ov.Choices) == 0 {
		return
	}
	b.addNonRow()
	choiceLines := wrapChoicesWithPrefix(m.ov.Choices, "  ", limit-1)
	spans := make([][]ovSpan, 0, len(choiceLines))
	for _, line := range choiceLines {
		spans = append(spans, []ovSpan{plain(line)})
	}
	b.addRow(ovRow{id: "choices"}, spans)
	b.addRow(ovRow{id: "decide"}, [][]ovSpan{{
		styled("  You decide with pear run for now.", m.styles.needFaint),
	}})
}

// stateLines returns the lines of the state row.
func (m *overviewScreen) stateLines(limit int) [][]ovSpan {
	symbol, symbolStyle := m.styles.symbolFor(m.ov.Symbol)
	if symbol == "" {
		symbol = " "
	}
	parts := ui.WrapWords(cleanText(m.ov.State), max(limit-3, 1))
	if len(parts) == 0 {
		parts = []string{""}
	}
	lines := make([][]ovSpan, 0, len(parts))
	lines = append(lines, []ovSpan{
		styled(symbol, symbolStyle),
		plain(" "),
		styled(parts[0], m.styles.id),
	})
	for _, part := range parts[1:] {
		lines = append(lines, []ovSpan{plain("  "), styled(part, m.styles.id)})
	}
	return lines
}

// wrapRowLines wraps the text of a row after a prefix, keeping the prefix width.
func wrapRowLines(prefix, text string, st lipgloss.Style, limit int) [][]ovSpan {
	parts := ui.WrapWords(text, max(limit-1-ansiWidth(prefix), 1))
	if len(parts) == 0 {
		parts = []string{""}
	}
	pad := strings.Repeat(" ", ansiWidth(prefix))
	lines := make([][]ovSpan, 0, len(parts))
	for i, part := range parts {
		lead := prefix
		if i > 0 {
			lead = pad
		}
		lines = append(lines, []ovSpan{styled(lead+part, st)})
	}
	return lines
}

// specSpans returns the spans of the spec row.
func (m *overviewScreen) specSpans() []ovSpan {
	if m.ov.Spec.Path == "" {
		return []ovSpan{plain("Spec  none")}
	}
	text := "Spec  " + cleanText(m.ov.Spec.Name)
	if m.ov.Spec.Copy {
		text += " (copy)"
	}
	return []ovSpan{plain(text)}
}

// addNeeds adds the heading, items and more row of What needs you.
func (m *overviewScreen) addNeeds(b *ovBuilder, limit int) {
	b.addNonRow()
	heading := " " + cleanText(m.ov.NeedTitle)
	if m.ov.NeedTotal > 0 {
		heading += "  " + strconv.Itoa(m.ov.NeedTotal)
	}
	b.addNonRow(styled(heading, m.styles.needYellow))
	idWidth := 6
	for _, item := range m.ov.Needs {
		idWidth = max(idWidth, ansiWidth(cleanText(item.ID))+2)
	}
	idWidth = min(idWidth, 24)
	wrapWidth := max(limit-(1+2+idWidth), 1)
	for _, item := range m.ov.Needs {
		id := padCell(cleanText(item.ID), idWidth)
		text := truncateCell(cleanText(item.Text), wrapWidth)
		spans := []ovSpan{plain("  " + id)}
		if item.Problem {
			spans = append(spans, styled(text, m.styles.needRed))
		} else {
			spans = append(spans, plain(text))
		}
		phase := item.Phase
		if phase == "" {
			phase = m.ov.Current
		}
		lookup := item.Lookup
		if lookup == "" {
			lookup = app.EntryLookup(item.ID)
		}
		b.addRow(ovRow{
			id: "item:" + item.ID, enter: actionItem, phase: phase, item: lookup,
		}, [][]ovSpan{spans})
	}
	if m.ov.More > 0 {
		phase := m.ov.Current
		if len(m.ov.Needs) > 0 && m.ov.Needs[0].Phase != "" {
			phase = m.ov.Needs[0].Phase
		}
		b.addRow(ovRow{
			id: "more", enter: actionMore, phase: phase,
		}, [][]ovSpan{{
			styled("  "+strconv.Itoa(m.ov.More)+" more", m.styles.needFaint),
		}})
	}
}

// phaseLines returns the lines of one phase row.
func (m *overviewScreen) phaseLines(phase app.PhaseResult, limit int) [][]ovSpan {
	state := displayState(m.ov.Gate, phase.Phase, phase.State)
	symbol, symbolStyle := m.styles.symbolFor(state)
	if symbol == "" {
		symbol = " "
	}
	nameStyle := lipgloss.NewStyle()
	if phase.Phase == m.ov.Current {
		nameStyle = m.styles.id
	}
	version := ""
	if phase.Version > 0 {
		version = "v" + strconv.Itoa(phase.Version)
	}
	prefix := []ovSpan{
		plain("  "),
		styled(symbol, symbolStyle),
		plain("  "),
		styled(padCell(cleanText(string(phase.Phase)), 11), nameStyle),
		plain(padCell(version, 4)),
	}
	result := cleanText(phase.Result)
	if result == "" {
		return [][]ovSpan{prefix}
	}
	wrapWidth := max(limit-(1+20), 1)
	lines := ui.WrapWords(result, wrapWidth)
	spans := make([][]ovSpan, 0, len(lines))
	first := append(append([]ovSpan{}, prefix...), plain(lines[0]))
	spans = append(spans, first)
	for _, line := range lines[1:] {
		spans = append(spans, []ovSpan{plain(strings.Repeat(" ", 20) + line)})
	}
	return spans
}

// addChanges adds the rows of the Changes section.
func (m *overviewScreen) addChanges(b *ovBuilder, limit int) {
	changes := m.ov.Changes
	b.addNonRow()
	heading := "Changes  none yet"
	switch {
	case changes.Branch != "" && changes.Base != "":
		heading = "Changes  " + cleanText(changes.Branch) + " → " + cleanText(changes.Base)
	case changes.Branch != "":
		heading = "Changes  " + cleanText(changes.Branch)
	}
	b.addRow(ovRow{id: "changes"}, [][]ovSpan{{plain(heading)}})
	if changes.Missing {
		b.addRow(ovRow{id: "nocommits"}, [][]ovSpan{{
			plain("  The branch " + cleanText(changes.Branch) + " does not exist."),
		}})
	} else if changes.Commits == 0 {
		b.addRow(ovRow{id: "nocommits"}, [][]ovSpan{{
			plain("  This task has no commits yet."),
		}})
	} else {
		b.addRow(ovRow{id: "commits"}, [][]ovSpan{{
			plain("  " + countNoun(changes.Commits, "commit")),
		}})
	}
	if changes.Size.Files > 0 {
		spans := []ovSpan{
			plain("  " + countNoun(changes.Size.Files, "file") + "  "),
			styled("+"+strconv.Itoa(changes.Size.Added), m.styles.added),
			plain(" "),
			styled("−"+strconv.Itoa(changes.Size.Removed), m.styles.removed),
		}
		if changes.PullRequest {
			spans = append(spans, plain("  the diff of the pull request"))
		}
		b.addRow(ovRow{id: "size"}, [][]ovSpan{spans})
	}
	if changes.Problem != "" {
		b.addRow(ovRow{id: "problem"}, wrapRowLines("  ", cleanText(changes.Problem), m.styles.errorStyle, limit))
	}
}

// addWorktree adds the Worktree row and, when open, its Folder row.
func (m *overviewScreen) addWorktree(b *ovBuilder, contentWidth int) {
	b.addNonRow()
	symbol := "▸"
	if m.worktreeOpen {
		symbol = "▾"
	}
	style := m.styles.id
	if m.worktreeOpen {
		style = m.styles.needYellow.Bold(true)
	}
	spans := []ovSpan{styled(symbol+" ", style), styled("Worktree", style)}
	if m.worktreeHasSize {
		spans = append(spans, styled("  up to "+worktree.FormatSize(m.worktreeSize), m.styles.needFaint))
	}
	b.addRow(ovRow{id: idWorktree, enter: actionWorktree, open: actionWorktree}, [][]ovSpan{spans})
	if !m.worktreeOpen {
		return
	}
	lines := m.worktreeFolderLines(contentWidth)
	b.addRow(ovRow{id: idWorktreeFolder, open: actionWorktree}, lines)
}

// worktreeFolderLines returns the lines of the Folder row. A long path wraps
// so that the whole path is readable, also at 80 columns.
func (m *overviewScreen) worktreeFolderLines(contentWidth int) [][]ovSpan {
	const prefix = "    Folder  "
	const hint = "o opens it in your editor"
	width := max(contentWidth-1, 1)
	pathText := cleanText(m.ov.Worktree.Name)
	if pathText == "" {
		pathText = cleanText(m.ov.Worktree.Path)
	}
	parts := wrapPathText(pathText, max(width-len([]rune(prefix)), 1))
	lines := make([][]ovSpan, 0, len(parts)+1)
	for i, part := range parts {
		lead := strings.Repeat(" ", len([]rune(prefix)))
		if i == 0 {
			lead = prefix
		}
		lines = append(lines, []ovSpan{styled(lead, m.styles.needFaint), plain(part)})
	}
	hintText := "   " + hint
	last := len(lines) - 1
	lastWidth := ansiWidth(prefix) + ansiWidth(parts[last])
	if lastWidth+ansiWidth(hintText) <= width {
		lines[last] = append(lines[last], plain("   "), styled(hint, m.styles.needFaint))
		return lines
	}
	lines = append(lines, []ovSpan{
		styled(strings.Repeat(" ", len([]rune(prefix))), m.styles.needFaint),
		styled(hint, m.styles.needFaint),
	})
	return lines
}

// wrapPathText cuts a path into chunks that fit in width cells.
func wrapPathText(text string, width int) []string {
	if width <= 0 || text == "" {
		return []string{text}
	}
	var lines []string
	var current strings.Builder
	currentWidth := 0
	for _, r := range text {
		runeWidth := ansiWidth(string(r))
		if currentWidth+runeWidth > width && currentWidth > 0 {
			lines = append(lines, current.String())
			current.Reset()
			currentWidth = 0
		}
		current.WriteRune(r)
		currentWidth += runeWidth
	}
	if current.Len() > 0 || len(lines) == 0 {
		lines = append(lines, current.String())
	}
	return lines
}

// wrapChoicesWithPrefix joins choices with three spaces and breaks only
// between choices, with the prefix at the start of each line. A choice wider
// than the line is wrapped inside itself.
func wrapChoicesWithPrefix(choices []string, prefix string, limit int) []string {
	lines := make([]string, 0, len(choices))
	current := prefix
	choiceWidth := max(limit-ansiWidth(prefix), 1)
	for _, raw := range choices {
		parts := wrapPlain(cleanText(raw), choiceWidth)
		if len(parts) == 0 {
			parts = []string{""}
		}
		for i, part := range parts {
			if i == 0 {
				if current != prefix && ansiWidth(current+threeSpaces+part) > limit {
					lines = append(lines, current)
					current = prefix + part
					continue
				}
				if current == prefix {
					current += part
				} else {
					current += threeSpaces + part
				}
				continue
			}
			lines = append(lines, current)
			current = prefix + part
		}
	}
	lines = append(lines, current)
	return lines
}

// countNoun returns a count with a singular or plural noun.
func countNoun(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// ansiWidth returns the cell width of text.
func ansiWidth(text string) int {
	return lipgloss.Width(text)
}

// view renders the body of the overview.
func (m *overviewScreen) view(width, height int) string {
	if height <= 0 {
		return ""
	}
	contentWidth := bodyWidth(width)
	lines, rows := m.buildRows(contentWidth)
	if len(rows) > 0 {
		m.cursorPos = min(max(m.cursorPos, 0), len(rows)-1)
	}
	offset := m.scrollOffset(lines, height)
	barStart, barEnd := scrollBarBounds(len(lines), height, offset)
	var sidebar []string
	if width >= 110 {
		sidebar = m.sidebarLines(overviewSelected)
	}
	out := make([]string, 0, height)
	for i := range height {
		bar := i >= barStart && i < barEnd
		out = append(out, m.bodyRow(lines, sidebar, offset+i, i, bar, contentWidth, width))
	}
	return strings.Join(out, "\n")
}

// bodyWidth returns the width of the content part of the body.
func bodyWidth(width int) int {
	if width >= 110 {
		return max(width-27, 1)
	}
	return max(width, 1)
}

// scrollOffset returns the scroll offset that keeps the cursor in the middle.
func (m *overviewScreen) scrollOffset(lines []ovLine, height int) int {
	cursorLine := -1
	for i, line := range lines {
		if line.row == m.cursorPos && line.first {
			cursorLine = i
			break
		}
	}
	if len(lines) <= height || cursorLine < 0 {
		return 0
	}
	return clampOffset(cursorLine-height/2, len(lines)-height)
}

// bodyRow renders one body row with its sidebar and scroll bar.
func (m *overviewScreen) bodyRow(lines []ovLine, sidebar []string, index, screenRow int, bar bool, contentWidth, width int) string {
	line := ovLine{row: -1}
	if index >= 0 && index < len(lines) {
		line = lines[index]
	}
	selected := line.row >= 0 && line.row == m.cursorPos
	content := m.renderLine(line, selected, contentWidth, bar)
	if width < 110 {
		return content
	}
	left := ""
	if screenRow >= 0 && screenRow < len(sidebar) {
		left = sidebar[screenRow]
	}
	return padVisible(left) + "│" + content
}

// renderLine renders one body line with cursor, padding and scroll bar.
func (m *overviewScreen) renderLine(line ovLine, selected bool, contentWidth int, bar bool) string {
	target := contentWidth
	if bar {
		target = max(contentWidth-1, 0)
	}
	var b strings.Builder
	if line.row >= 0 {
		marker := " "
		if selected && line.first {
			marker = "›"
		}
		if selected {
			b.WriteString(m.styles.selected(m.styles.cursor, true).Render(marker))
		} else {
			b.WriteString(marker)
		}
	}
	for _, span := range line.spans {
		if selected {
			b.WriteString(m.styles.selected(span.style, true).Render(span.text))
			continue
		}
		b.WriteString(span.style.Render(span.text))
	}
	text := b.String()
	if selected || bar {
		text = truncateANSI(text, target)
		if width := lipgloss.Width(text); width < target {
			pad := strings.Repeat(" ", target-width)
			if selected {
				pad = m.styles.cursorRow.Render(pad)
			}
			text += pad
		}
	}
	if bar {
		text += "┃"
	}
	return text
}

// truncateANSI cuts styled text to width cells.
func truncateANSI(text string, width int) string {
	if lipgloss.Width(text) <= width {
		return text
	}
	return ansi.Truncate(text, width, "")
}
