package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// phaseRow is one cursorable row of the phase screen.
type phaseRow struct {
	key  string
	node *phaseNode
}

// phaseLayout holds the lines and rows of one phase screen.
type phaseLayout struct {
	lines []ovLine
	rows  []phaseRow
}

// layoutBuilder collects the lines and rows of a phase page.
type layoutBuilder struct {
	layout    phaseLayout
	prose     *prose
	styles    styles
	page      app.PhasePage
	open      map[string]bool
	changed   map[string]int
	forceOpen bool
	width     int
	limit     int
	contentW  int
}

// buildLines builds the display lines and cursorable rows of the phase screen.
func (m *phaseScreen) buildLines(contentWidth int) phaseLayout {
	return m.buildLinesForce(contentWidth, false)
}

// buildLinesForce builds the lines, optionally with every node open.
func (m *phaseScreen) buildLinesForce(contentWidth int, forceOpen bool) phaseLayout {
	b := &layoutBuilder{
		prose: m.prose, styles: m.styles, page: m.page,
		open: m.open, changed: m.changed, width: m.width, contentW: contentWidth,
		limit:     min(maxProseWidth, max(contentWidth-1, 1)),
		forceOpen: forceOpen,
	}
	if m.missing() {
		b.addLine(-1, false, plain(" "), styled(m.missingNotice(), b.styles.id))
		return b.layout
	}
	m.addStateLines(b)
	if m.page.Problem != "" && m.page.Raw != "" || m.page.Problem != "" && len(m.tree.sections) == 0 {
		b.addProblemPage(m.page.Problem, m.page.Raw)
	}
	b.addBlank()
	b.addChoices(m.page.Choices)
	m.addTextLines(b, m.tree, len(m.tree.sections) > 0 || m.page.Problem == "")
	if len(m.tree.sections) > 0 {
		for i, node := range m.tree.sections {
			if i > 0 {
				b.addBlank()
			}
			b.addNode(node, 0, b.isOpen(node), 0)
		}
	}
	return b.layout
}

// addStateLines adds the state line and the lines under it.
func (m *phaseScreen) addStateLines(b *layoutBuilder) {
	m.addStateLine(b)
	if m.hasChange {
		if m.hasBar {
			width := max(b.limit-5, 1)
			for _, line := range b.prose.block(m.change, width) {
				b.addLine(-1, false, plain(threeSpaces), styled("┃ ", b.styles.agent), plain(line))
				b.markLastSearch()
			}
		} else {
			for _, line := range wrapPlain(m.change, max(b.limit-3, 1)) {
				b.addLine(-1, false, plain(threeSpaces), styled(line, b.styles.needFaint))
				b.markLastSearch()
			}
		}
	}
	if m.page.Warning != "" {
		for _, line := range wrapPlain(m.page.Warning, max(b.limit-3, 1)) {
			b.addLine(-1, false, plain(threeSpaces), styled(line, m.styles.needYellow))
		}
	}
	for _, fact := range m.page.Facts {
		b.addFact(fact)
	}
	if m.page.GateLine != "" {
		for _, line := range wrapPlain(m.page.GateLine, max(b.limit-3, 1)) {
			b.addLine(-1, false, plain(threeSpaces), styled(line, m.styles.needFaint))
		}
	}
}

// addStateLine adds the state line, wrapping it when its parts do not fit.
func (m *phaseScreen) addStateLine(b *layoutBuilder) {
	symbol, symbolStyle := b.styles.symbolFor(b.page.Symbol)
	if symbol == "" {
		symbol = " "
	}
	prefix, rest := splitStateText(string(b.page.Phase), b.page.State)
	_, restStyle := b.styles.symbolFor(b.page.Symbol)
	left := []ovSpan{
		plain(" "),
		styled(symbol, symbolStyle),
		plain(" "),
		styled(prefix, b.styles.id),
	}
	if rest != "" {
		left = append(left, plain(" "), styled(rest, restStyle))
	}
	right := stateRightText(b.page)
	leftWidth := spansWidth(left)
	if right == "" && leftWidth <= b.contentW {
		b.addLine(-1, false, left...)
		return
	}
	if right != "" && leftWidth+1+ansiWidth(right) <= b.contentW {
		b.addLine(-1, false, b.stateSpans()...)
		return
	}
	stateText := prefix
	if rest != "" {
		stateText += " " + rest
	}
	stateLines := wrapPlain(stateText, max(b.limit-3, 1))
	if len(stateLines) == 0 {
		stateLines = []string{""}
	}
	b.addLine(-1, false, plain(" "), styled(symbol, symbolStyle), plain(" "+stateLines[0]))
	for _, line := range stateLines[1:] {
		b.addLine(-1, false, plain(threeSpaces+line))
	}
	if right != "" {
		for _, line := range wrapPlain(right, max(b.limit-3, 1)) {
			b.addLine(-1, false, plain(threeSpaces), styled(line, b.styles.needFaint))
		}
	}
}

// addFact adds one fact, with the next lines below its value.
func (b *layoutBuilder) addFact(fact string) {
	fact = cleanText(fact)
	if fact == "" {
		return
	}
	label, value, ok := strings.Cut(fact, "  ")
	label, value = strings.TrimSpace(label), strings.TrimSpace(value)
	if !ok || value == "" || 3+ansiWidth(label)+2 >= b.limit {
		for _, line := range wrapPlain(fact, max(b.limit-3, 1)) {
			b.addLine(-1, false, plain(threeSpaces+line), styled("", b.styles.needFaint))
			b.markLastSearch()
		}
		return
	}
	width := max(b.limit-3-ansiWidth(label)-2, 1)
	lines := wrapPlain(value, width)
	if len(lines) == 0 {
		lines = []string{""}
	}
	b.addLine(-1, false, plain(threeSpaces), styled(label, b.styles.needFaint),
		plain("  "+lines[0]))
	b.markLastSearch()
	for _, line := range lines[1:] {
		b.addLine(-1, false, plain(threeSpaces+spaces(ansiWidth(label)+2)+line))
		b.markLastSearch()
	}
}

// stateSpans returns the left and right parts of a short state line.
func (b *layoutBuilder) stateSpans() []ovSpan {
	symbol, symbolStyle := b.styles.symbolFor(b.page.Symbol)
	if symbol == "" {
		symbol = " "
	}
	prefix, rest := splitStateText(string(b.page.Phase), b.page.State)
	_, restStyle := b.styles.symbolFor(b.page.Symbol)
	left := []ovSpan{
		plain(" "),
		styled(symbol, symbolStyle),
		plain(" "),
		styled(prefix, b.styles.id),
	}
	if rest != "" {
		left = append(left, plain(" "), styled(rest, restStyle))
	}
	right := stateRightText(b.page)
	if right == "" {
		return left
	}
	rightWidth := ansiWidth(right)
	leftWidth := spansWidth(left)
	rightStartSpan := b.contentW - 3 - rightWidth
	gap := max(rightStartSpan-leftWidth, 1)
	spans := append(left, plain(strings.Repeat(" ", gap)))
	return append(spans, styled(right, b.styles.needFaint))
}

// splitStateText splits a state text into the phase name and the part after it.
func splitStateText(phase, state string) (string, string) {
	prefix, rest, found := strings.Cut(state, " ")
	if !found || prefix != phase {
		return state, ""
	}
	return prefix, rest
}

// stateRightText returns the version and model at the right of the state line.
func stateRightText(page app.PhasePage) string {
	var parts []string
	if page.Version > 0 {
		parts = append(parts, "v"+strconv.Itoa(page.Version))
	}
	if page.Model != "" {
		parts = append(parts, cleanText(page.Model))
	}
	return strings.Join(parts, " · ")
}

// addProblemPage adds the reason and the original text of an unreadable file.
// The original text is one cursorable row with many lines, so that the normal
// scrolling reaches every line.
func (b *layoutBuilder) addProblemPage(problem, raw string) {
	for _, line := range wrapPlain(problem, max(b.limit-3, 1)) {
		b.addLine(-1, false, plain(threeSpaces), styled(line, b.styles.errorStyle))
	}
	if strings.TrimSpace(raw) == "" {
		return
	}
	b.addBlank()
	row := len(b.layout.rows)
	b.layout.rows = append(b.layout.rows, phaseRow{
		key: rawRowKey, node: &phaseNode{key: rawRowKey, title: strings.TrimSpace(problem)},
	})
	for i, line := range literalLines(raw, max(b.limit-3, 1)) {
		add := b.addLine
		if i == 0 {
			add = b.addHead
		}
		add(row, i == 0, plain(spaces(2)+line))
	}
}

// addChoices adds the choices of a gate and the line that explains them.
func (b *layoutBuilder) addChoices(choices []string) {
	if len(choices) == 0 {
		return
	}
	for _, line := range wrapChoicesWithPrefix(choices, threeSpaces, b.limit) {
		b.addLine(-1, false, plain(line))
	}
	b.addLine(-1, false, plain(threeSpaces), styled("You decide with pear run for now.", b.styles.needFaint))
	b.addBlank()
}

// addTextLines adds the text above the summary and the summary.
func (m *phaseScreen) addTextLines(b *layoutBuilder, tree *phaseTree, withSummary bool) {
	hadText := false
	for _, text := range tree.topTexts {
		if lines := b.prose.block(text, max(b.limit-3, 1)); len(lines) > 0 {
			for _, line := range lines {
				b.addLine(-1, false, plain(threeSpaces+line))
				b.markLastSearch()
			}
			hadText = true
			b.addBlank()
		}
	}
	if !withSummary || strings.TrimSpace(tree.summary) == "" {
		return
	}
	for _, line := range b.prose.block(tree.summary, max(b.limit-3, 1)) {
		b.addLine(-1, false, plain(threeSpaces+line))
		b.markLastSearch()
	}
	if hadText || len(tree.sections) > 0 {
		b.addBlank()
	}
}

// addLine adds one line that belongs to row.
func (b *layoutBuilder) addLine(row int, first bool, spans ...ovSpan) {
	b.layout.lines = append(b.layout.lines, ovLine{spans: spans, row: row, first: first})
}

// addHead adds one line of the header of a row: its ID, title and remarks.
func (b *layoutBuilder) addHead(row int, first bool, spans ...ovSpan) {
	b.addLine(row, first, spans...)
	b.layout.lines[len(b.layout.lines)-1].head = true
}

// markLastSearch marks the last added line as searchable text above sections.
func (b *layoutBuilder) markLastSearch() {
	if n := len(b.layout.lines); n > 0 {
		b.layout.lines[n-1].search = true
	}
}

// addBlank adds one empty line when the last line is not empty.
func (b *layoutBuilder) addBlank() {
	if n := len(b.layout.lines); n > 0 && len(b.layout.lines[n-1].spans) == 0 {
		return
	}
	b.layout.lines = append(b.layout.lines, ovLine{row: -1})
}

// addNode adds one node and its visible children.
func (b *layoutBuilder) addNode(node *phaseNode, indent int, op bool, idWidth int) {
	row := len(b.layout.rows)
	b.layout.rows = append(b.layout.rows, phaseRow{key: node.key, node: node})
	if node.section {
		b.addSectionHeader(node, row, indent, op)
		if op {
			b.addSectionBody(node, row, indent)
		}
		return
	}
	b.addItem(node, row, indent, idWidth, op)
	if op {
		childWidth := idColumnWidth(node.children)
		for _, child := range node.children {
			b.addNode(child, indent+2, b.isOpen(child), childWidth)
		}
		b.addBlank()
	}
}

// isOpen reports whether a node is open from the open map or its default.
func (b *layoutBuilder) isOpen(node *phaseNode) bool {
	if b.forceOpen {
		return true
	}
	if value, ok := b.open[node.key]; ok {
		return value
	}
	return node.startsOpen
}

// sectionRemark is one remark after a section title.
type sectionRemark struct {
	text  string
	style lipgloss.Style
}

// sectionRemarks returns the count, side and problem remarks of a section.
func (b *layoutBuilder) sectionRemarks(node *phaseNode) []sectionRemark {
	var parts []sectionRemark
	if node.count != "" {
		parts = append(parts, sectionRemark{cleanText(node.count), b.styles.count})
	}
	if node.problem != "" {
		if node.side != "" && node.side != cannotReadRemark {
			parts = append(parts, sectionRemark{cleanText(node.side), b.styles.needFaint})
		}
		parts = append(parts, sectionRemark{cannotReadRemark, b.styles.errorStyle})
		if remark := b.changedRemark(node.key); remark != "" {
			parts = append(parts, sectionRemark{remark, b.styles.needFaint})
		}
		return parts
	}
	if side := b.nodeSide(node); side != "" {
		parts = append(parts, sectionRemark{side, b.styles.needFaint})
	}
	return parts
}

// addSectionHeader adds the first line or lines of a section. A closed title is
// cut with an ellipsis and keeps its remarks; an open title wraps completely.
func (b *layoutBuilder) addSectionHeader(node *phaseNode, row, indent int, op bool) {
	arrow := "▸"
	if op {
		arrow = "▾"
	}
	titleStyle := b.styles.id
	if node.needs {
		titleStyle = b.styles.needYellow.Bold(true)
	}
	prefix := []ovSpan{
		plain(spaces(indent)),
		styled(arrow, b.styles.needFaint),
		plain(" "),
	}
	prefixWidth := spansWidth(prefix)
	remarks := b.sectionRemarks(node)
	if !op {
		spans, suffixWidth := sectionRemarkSpans(remarks)
		if suffixWidth > max(b.limit-(1+prefixWidth)-1, 0) {
			text := truncateCell(remarkPlain(remarks), max(b.limit-(1+prefixWidth)-1, 1))
			spans = []ovSpan{plain("  "), styled(text, b.styles.needFaint)}
			suffixWidth = ansiWidth(spans[0].text) + ansiWidth(text)
		}
		available := max(b.limit-(1+prefixWidth)-suffixWidth, 1)
		title := truncateCell(cleanText(node.title), available)
		all := append(append([]ovSpan{}, prefix...), styled(title, titleStyle))
		all = append(all, spans...)
		b.addHead(row, true, all...)
		return
	}
	titleWidth := max(b.limit-(1+prefixWidth), 1)
	titleLines := wrapPlain(node.title, titleWidth)
	if len(titleLines) == 0 {
		titleLines = []string{""}
	}
	suffix, suffixWidth := sectionRemarkSpans(remarks)
	lastWidth := 1 + prefixWidth + ansiWidth(titleLines[len(titleLines)-1])
	fitLast := suffixWidth > 0 && lastWidth+suffixWidth <= b.limit
	for i, line := range titleLines {
		spans := []ovSpan{}
		if i == 0 {
			spans = append(spans, prefix...)
		} else {
			spans = append(spans, plain(spaces(prefixWidth)))
		}
		spans = append(spans, styled(line, titleStyle))
		if fitLast && i == len(titleLines)-1 {
			spans = append(spans, suffix...)
		}
		b.addHead(row, i == 0, spans...)
	}
	if len(remarks) == 0 || fitLast {
		return
	}
	width := max(b.limit-(1+prefixWidth), 1)
	for _, remark := range remarks {
		for _, line := range wrapPlain(remark.text, width) {
			b.addHead(row, false, plain(spaces(prefixWidth)), styled(line, remark.style))
		}
	}
}

// sectionRemarkSpans returns the spans and width of section remarks.
func sectionRemarkSpans(remarks []sectionRemark) ([]ovSpan, int) {
	var spans []ovSpan
	width := 0
	for _, remark := range remarks {
		spans = append(spans, plain("  "), styled(remark.text, remark.style))
		width += 2 + ansiWidth(remark.text)
	}
	return spans, width
}

// remarkPlain returns the section remarks as one text.
func remarkPlain(remarks []sectionRemark) string {
	parts := make([]string, 0, len(remarks))
	for _, remark := range remarks {
		parts = append(parts, remark.text)
	}
	return strings.Join(parts, "  ")
}

// addSectionBody adds the text, problem and items of an open section.
func (b *layoutBuilder) addSectionBody(node *phaseNode, row, indent int) {
	contentIndent := indent + 2
	width := max(b.limit-(indent+3), 1)
	if node.problem != "" {
		b.addLine(row, false, plain(spaces(contentIndent)), styled("pear cannot read this section", b.styles.errorStyle))
		for _, line := range wrapPlain(node.problem, width) {
			b.addLine(row, false, plain(spaces(contentIndent)+line))
		}
		for _, line := range literalLines(node.raw, width) {
			b.addLine(row, false, plain(spaces(contentIndent)+line))
		}
	} else {
		b.addParts(node, row, contentIndent, width)
	}
	childWidth := idColumnWidth(node.children)
	for _, child := range node.children {
		childIndent := indent + 3
		if child.section {
			childIndent = indent + 2
		}
		b.addNode(child, childIndent, b.isOpen(child), childWidth)
	}
}

// addItem adds one item row and its parts and children when open.
func (b *layoutBuilder) addItem(node *phaseNode, row, indent, idWidth int, op bool) {
	titleCol := indent + 2
	if node.id != "" {
		titleCol += idWidth
	}
	arrow := "▸"
	if op {
		arrow = "▾"
	}
	prefix := []ovSpan{
		plain(spaces(max(indent-1, 0))),
		styled(arrow, b.styles.needFaint),
		plain(" "),
	}
	colWidth := max(idWidth-2, 0)
	if node.id != "" {
		if op && ansiWidth(cleanText(node.id)) > colWidth {
			b.addLongIDOpen(node, row, titleCol, prefix)
			return
		}
		id := padCell(truncateCell(cleanText(node.id), colWidth), colWidth)
		prefix = append(prefix, styled(id, b.styles.id), plain("  "))
	}
	if !op {
		b.addClosedItem(node, row, prefix, titleCol)
		return
	}
	right := joinSide(node.count, b.nodeSide(node))
	rightText := b.cellLine(right, b.limit)
	rightWidth := ansiWidth(rightText)
	inlineRight := rightText != "" && rightWidth <= max(b.limit-titleCol-10, 1)
	titleWidth := max(b.limit-titleCol, 1)
	if inlineRight {
		titleWidth = max(b.limit-titleCol-rightWidth-1, 1)
	}
	titleLines := b.prose.cell(node.title, titleWidth)
	if len(titleLines) == 0 {
		titleLines = []string{""}
	}
	firstLine := append(append([]ovSpan{}, prefix...), plain(titleLines[0]))
	if inlineRight {
		rightStartSpan := b.contentW - 3 - rightWidth
		gap := max(rightStartSpan-spansWidth(firstLine), 1)
		firstLine = append(firstLine, plain(strings.Repeat(" ", gap)), styled(rightText, b.styles.needFaint))
	}
	b.addHead(row, true, firstLine...)
	for _, line := range titleLines[1:] {
		b.addHead(row, false, plain(spaces(titleCol-1)), plain(line))
	}
	width := max(b.limit-titleCol, 1)
	if rightText != "" && !inlineRight {
		for _, line := range b.prose.cell(right, width) {
			b.addHead(row, false, plain(spaces(titleCol-1)), styled(line, b.styles.needFaint))
		}
	}
	b.addParts(node, row, titleCol-1, width)
}

// addLongIDOpen shows an open item whose ID is wider than the ID column. The
// complete ID is on its first lines alone, then the title starts at the normal
// title column.
func (b *layoutBuilder) addLongIDOpen(node *phaseNode, row, titleCol int, prefix []ovSpan) {
	idStart := 1 + spansWidth(prefix)
	availableID := max(b.limit-idStart, 1)
	idLines := wrapPlain(node.id, availableID)
	first := append(append([]ovSpan{}, prefix...), plain(idLines[0]))
	b.addHead(row, true, first...)
	for _, line := range idLines[1:] {
		b.addHead(row, false, plain(spaces(idStart-1)), plain(line))
	}
	titleWidth := max(b.limit-titleCol, 1)
	for _, line := range b.prose.cell(node.title, titleWidth) {
		b.addHead(row, false, plain(spaces(titleCol-1)), plain(line))
	}
	right := joinSide(node.count, b.nodeSide(node))
	if right != "" {
		rightText := b.cellLine(right, b.limit)
		for _, line := range b.prose.cell(rightText, titleWidth) {
			b.addHead(row, false, plain(spaces(titleCol-1)), styled(line, b.styles.needFaint))
		}
	}
	b.addParts(node, row, titleCol-1, titleWidth)
}

// addClosedItem adds the one line of a closed item with its right remark.
func (b *layoutBuilder) addClosedItem(node *phaseNode, row int, prefix []ovSpan, titleCol int) {
	right := joinSide(node.count, b.nodeSide(node))
	rightText := b.cellLine(right, b.limit)
	rightWidth := ansiWidth(rightText)
	prefixWidth := spansWidth(prefix)
	maxRight := max(b.contentW-3-prefixWidth-2, 1)
	if rightWidth > maxRight {
		rightText = truncateCell(rightText, maxRight)
		rightWidth = ansiWidth(rightText)
	}
	available := b.contentW - 2 - titleCol
	if rightWidth > 0 {
		available -= rightWidth + 1
	}
	title := b.closedTitle(node.title, max(available, 1))
	spans := append(append([]ovSpan{}, prefix...), plain(title))
	if rightText != "" {
		rightStartSpan := b.contentW - 3 - rightWidth
		gap := max(rightStartSpan-spansWidth(spans), 1)
		spans = append(spans, plain(strings.Repeat(" ", gap)), styled(rightText, b.styles.needFaint))
	}
	b.addHead(row, true, spans...)
}

// joinSide joins the count and side remark with a comma.
func joinSide(count, side string) string {
	switch {
	case count != "" && side != "":
		return count + ", " + side
	case count != "":
		return count
	default:
		return side
	}
}

// closedTitle renders a closed title on one line, cut with an ellipsis.
func (b *layoutBuilder) closedTitle(title string, width int) string {
	lines := b.prose.cell(title, max(width, 1))
	text := strings.Join(lines, " ")
	if text == "" {
		return ""
	}
	if ansiWidth(ansi.Strip(text)) <= width {
		return text
	}
	return ansi.Truncate(text, width, "…")
}

// cellLine renders one table cell as one line.
func (b *layoutBuilder) cellLine(text string, width int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	return strings.Join(b.prose.cell(text, max(width, 1)), " ")
}

// addParts adds the labelled fields and plain text of a node.
func (b *layoutBuilder) addParts(node *phaseNode, row, indent, width int) {
	for _, part := range node.parts {
		if part.Label == "" {
			for _, line := range b.prose.block(part.Text, width) {
				b.addLine(row, false, plain(spaces(indent)+line))
			}
			continue
		}
		values := b.prose.cell(part.Text, width)
		if len(values) == 0 {
			continue
		}
		valueWidth := ansiWidth(ansi.Strip(values[0]))
		if len(values) == 1 && valueWidth <= 40 && 1+indent+ansiWidth(part.Label)+2+valueWidth <= b.limit {
			b.addLine(row, false, plain(spaces(indent)),
				styled(cleanText(part.Label), b.styles.needFaint), plain("  "+values[0]))
			continue
		}
		for _, line := range wrapPlain(part.Label, max(width, 1)) {
			b.addLine(row, false, plain(spaces(indent)), styled(line, b.styles.needFaint))
		}
		for _, line := range values {
			b.addLine(row, false, plain(spaces(indent)+line))
		}
	}
}

// idColumnWidth returns the width of the ID column of a group of nodes.
func idColumnWidth(nodes []*phaseNode) int {
	longest := 0
	for _, node := range nodes {
		if node.id == "" {
			continue
		}
		longest = max(longest, ansiWidth(cleanText(node.id)))
	}
	if longest == 0 {
		return 0
	}
	return min(max(longest, 4), 24) + 2
}

// spaces returns n spaces.
func spaces(n int) string { return strings.Repeat(" ", max(n, 0)) }

// spansWidth returns the width of a list of spans.
func spansWidth(spans []ovSpan) int {
	total := 0
	for _, span := range spans {
		total += ansiWidth(span.text)
	}
	return total
}

// wrapPlain wraps plain text at spaces to width cells.
func wrapPlain(text string, width int) []string {
	text = cleanText(text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return ui.WrapWords(text, width)
}

// literalLines wraps plain text and keeps its line breaks and spaces.
func literalLines(text string, width int) []string {
	text = cleanText(text)
	if text == "" {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, strings.Split(ui.WrapLines(line, width), "\n")...)
	}
	return out
}

// view renders the phase body.
func (m *phaseScreen) view(width, height int) string {
	if height <= 0 {
		return ""
	}
	contentWidth := bodyWidth(width)
	layout := m.buildLines(contentWidth)
	m.keepCursorIn(layout.rows)
	offset := clampOffset(m.offset, max(len(layout.lines)-height, 0))
	m.offset = offset
	barStart, barEnd := scrollBarBounds(len(layout.lines), height, offset)
	var sidebar []string
	if width >= 110 {
		sidebar = m.overview.sidebarLines(string(m.phase))
	}
	highlights := m.currentHighlights(layout)
	out := make([]string, 0, height)
	for i := range height {
		bar := i >= barStart && i < barEnd
		var ranges []lipgloss.Range
		if highlights != nil {
			ranges = highlights[offset+i]
		}
		out = append(out, m.bodyRow(layout.lines, sidebar, offset+i, i, bar, contentWidth, width, ranges))
	}
	return strings.Join(out, "\n")
}

// bodyRow renders one body row with its sidebar and scroll bar.
func (m *phaseScreen) bodyRow(lines []ovLine, sidebar []string, index, screenRow int, bar bool, contentWidth, width int, ranges []lipgloss.Range) string {
	line := ovLine{row: -1}
	if index >= 0 && index < len(lines) {
		line = lines[index]
	}
	selected := line.head && line.row == m.cursorPos
	content := m.renderLine(line, selected, contentWidth, bar, ranges)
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
func (m *phaseScreen) renderLine(line ovLine, selected bool, contentWidth int, bar bool, ranges []lipgloss.Range) string {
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
	if len(ranges) > 0 {
		text = lipgloss.StyleRanges(text, ranges...)
	}
	if selected || bar {
		text = truncateANSI(text, target)
		if width := ansiWidth(text); width < target {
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
