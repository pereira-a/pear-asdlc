// Package markdown reads the Markdown blocks and inline text of artifacts.
package markdown

import "strings"

// Kind names the kind of a Markdown block.
type Kind string

// The kinds of Markdown blocks.
const (
	KindParagraph Kind = "paragraph"
	KindListItem  Kind = "list item"
	KindHeading   Kind = "heading"
	KindCode      Kind = "code"
	KindTable     Kind = "table"
)

// Block is one Markdown block.
type Block struct {
	Kind    Kind
	Text    string     // paragraph, list item and heading: one line. code: the original lines
	Level   int        // heading level, or the number of spaces before a list marker
	Marker  string     // list marker, for example "-" or "2."
	Columns []string   // table header cells
	Rows    [][]string // table rows, each with the cells that it has
}

// Blocks returns the Markdown blocks of text.
func Blocks(text string) []Block {
	lines := splitLines(text)
	var blocks []Block
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		block, next := nextBlock(lines, i)
		blocks = append(blocks, block)
		i = next
	}
	return blocks
}

// nextBlock reads the block that starts at lines[i] and returns the index of
// the line after it.
func nextBlock(lines []string, i int) (Block, int) {
	line := lines[i]
	if ch, n, ok := fenceStart(line); ok {
		return codeBlock(lines, i, ch, n)
	}
	if isTableStart(lines, i) {
		return tableBlock(lines, i)
	}
	if level, heading, ok := headingLine(line); ok {
		return Block{Kind: KindHeading, Level: level, Text: heading}, i + 1
	}
	if level, marker, itemText, ok := listItem(line); ok {
		text, next := continuationText(lines, i+1, itemText)
		return Block{Kind: KindListItem, Text: text, Level: level, Marker: marker}, next
	}
	text, next := continuationText(lines, i+1, strings.TrimSpace(line))
	return Block{Kind: KindParagraph, Text: text}, next
}

// codeBlock reads a fenced code block that starts at lines[i].
func codeBlock(lines []string, i int, ch byte, n int) (Block, int) {
	i++
	var code []string
	for i < len(lines) && !fenceEnd(lines[i], ch, n) {
		code = append(code, lines[i])
		i++
	}
	if i < len(lines) {
		i++
	}
	return Block{Kind: KindCode, Text: strings.Join(code, "\n")}, i
}

// tableBlock reads a table that starts at lines[i].
func tableBlock(lines []string, i int) (Block, int) {
	columns := parseTableRow(lines[i])
	i += 2
	var rows [][]string
	for i < len(lines) && strings.HasPrefix(lines[i], "|") {
		rows = append(rows, parseTableRow(lines[i]))
		i++
	}
	return Block{Kind: KindTable, Columns: columns, Rows: rows}, i
}

// continuationText joins the continuation lines of a paragraph or list item.
func continuationText(lines []string, i int, first string) (string, int) {
	parts := []string{first}
	for i < len(lines) && isContinuation(lines, i) {
		parts = append(parts, strings.TrimSpace(lines[i]))
		i++
	}
	return strings.Join(parts, " "), i
}

// Section is one heading and the text below it. A section with level 0 is
// the text above the first heading.
type Section struct {
	Heading string
	Level   int
	Text    string
}

// headingAt is a heading line found outside a code fence.
type headingAt struct {
	index int
	level int
	text  string
}

// splitLines normalizes line endings and splits text into lines.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(text, "\n")
}

// scanHeadings returns the ATX headings outside code fences, in line order.
func scanHeadings(lines []string) []headingAt {
	var headings []headingAt
	inFence := false
	var fenceCh byte
	fenceLen := 0
	for i, line := range lines {
		if inFence {
			if fenceEnd(line, fenceCh, fenceLen) {
				inFence = false
			}
			continue
		}
		if ch, n, ok := fenceStart(line); ok {
			inFence = true
			fenceCh = ch
			fenceLen = n
			continue
		}
		if level, heading, ok := headingLine(line); ok {
			headings = append(headings, headingAt{index: i, level: level, text: heading})
		}
	}
	return headings
}

// Sections splits text at the headings of at most maxLevel. Headings with
// extra spaces are still headings, and every heading of level 1 or 2 ends the
// section before it.
func Sections(text string, maxLevel int) []Section {
	lines := splitLines(text)
	headings := scanHeadings(lines)
	var sections []Section
	start := 0
	heading := ""
	level := 0
	hasHeading := false
	flush := func(end int) {
		body := strings.TrimSpace(strings.Join(lines[start:end], "\n"))
		if !hasHeading && body == "" {
			return
		}
		sections = append(sections, Section{Heading: heading, Level: level, Text: body})
	}
	for _, h := range headings {
		if h.level > maxLevel {
			continue
		}
		flush(h.index)
		start = h.index + 1
		heading = h.text
		level = h.level
		hasHeading = true
	}
	flush(len(lines))
	return sections
}

// TrailingSection returns the text below the first heading with the given
// level and text, up to the end of text. Unlike Sections, inner headings do
// not end it. It reports whether the heading exists.
func TrailingSection(text string, level int, heading string) (string, bool) {
	lines := splitLines(text)
	for _, h := range scanHeadings(lines) {
		if h.level == level && h.text == heading {
			return strings.TrimSpace(strings.Join(lines[h.index+1:], "\n")), true
		}
	}
	return "", false
}

// Intro returns the text above the first heading of level 3 or more, and the
// text of the headings at that level.
func Intro(text string) (intro string, headings []string) {
	lines := splitLines(text)
	found := scanHeadings(lines)
	first := -1
	for i, h := range found {
		if h.level >= 3 {
			first = i
			break
		}
	}
	if first < 0 {
		return strings.TrimSpace(strings.Join(lines, "\n")), nil
	}
	intro = strings.TrimSpace(strings.Join(lines[:found[first].index], "\n"))
	firstLevel := found[first].level
	for _, h := range found[first:] {
		if h.level == firstLevel {
			headings = append(headings, h.text)
		}
	}
	return intro, headings
}

// isContinuation reports whether lines[i] continues a paragraph or list item.
func isContinuation(lines []string, i int) bool {
	line := lines[i]
	if strings.TrimSpace(line) == "" {
		return false
	}
	if _, _, ok := fenceStart(line); ok {
		return false
	}
	if isTableStart(lines, i) {
		return false
	}
	if _, _, ok := headingLine(line); ok {
		return false
	}
	if _, _, _, ok := listItem(line); ok {
		return false
	}
	return true
}

// fenceStart reports whether line starts a fenced code block.
func fenceStart(line string) (byte, int, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if trimmed == "" {
		return 0, 0, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

// fenceEnd reports whether line ends a fenced code block.
func fenceEnd(line string, ch byte, length int) bool {
	trimmed := strings.TrimSpace(line)
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < length {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
}

// headingLine returns the level and text of an ATX heading line.
func headingLine(line string) (int, string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level == len(trimmed) {
		return 0, "", false
	}
	if trimmed[level] != ' ' && trimmed[level] != '\t' {
		return 0, "", false
	}
	return level, strings.TrimSpace(trimmed[level:]), true
}

// listItem returns the level, marker and text of a list item line.
func listItem(line string) (int, string, string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	level := len(line) - len(trimmed)
	if trimmed == "" {
		return 0, "", "", false
	}
	if (trimmed[0] == '-' || trimmed[0] == '*' || trimmed[0] == '+') &&
		len(trimmed) > 1 && trimmed[1] == ' ' {
		return level, string(trimmed[0]), strings.TrimSpace(trimmed[2:]), true
	}
	j := 0
	for j < len(trimmed) && trimmed[j] >= '0' && trimmed[j] <= '9' {
		j++
	}
	if j > 0 && j+1 < len(trimmed) && trimmed[j] == '.' && trimmed[j+1] == ' ' {
		return level, trimmed[:j+1], strings.TrimSpace(trimmed[j+2:]), true
	}
	return 0, "", "", false
}

// isTableStart reports whether lines[i] starts a table with a valid delimiter row.
func isTableStart(lines []string, i int) bool {
	if i+1 >= len(lines) {
		return false
	}
	if !strings.HasPrefix(lines[i], "|") || !strings.HasPrefix(lines[i+1], "|") {
		return false
	}
	header := parseTableRow(lines[i])
	delimiter := parseTableRow(lines[i+1])
	if len(header) == 0 || len(delimiter) != len(header) {
		return false
	}
	for _, cell := range delimiter {
		if !isDelimiterCell(cell) {
			return false
		}
	}
	return true
}

// isDelimiterCell reports whether cell is a table delimiter cell.
func isDelimiterCell(cell string) bool {
	cell = strings.TrimSpace(cell)
	cell = strings.TrimPrefix(cell, ":")
	cell = strings.TrimSuffix(cell, ":")
	if cell == "" {
		return false
	}
	for i := 0; i < len(cell); i++ {
		if cell[i] != '-' {
			return false
		}
	}
	return true
}

// parseTableRow returns the cells of a table line.
func parseTableRow(line string) []string {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "|") {
		return nil
	}
	s = s[1:]
	var cells []string
	var cur strings.Builder
	inCode := false
	tickLen := 0
	endedWithPipe := false
	for i := 0; i < len(s); {
		// Accept an escaped pipe inside a code span too, because models often
		// forget the backslash rules for code spans.
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' {
			cur.WriteByte('|')
			i += 2
			endedWithPipe = false
			continue
		}
		if s[i] == '`' {
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			run := j - i
			if !inCode {
				inCode = true
				tickLen = run
			} else if run == tickLen {
				inCode = false
				tickLen = 0
			}
			cur.WriteString(s[i:j])
			i = j
			endedWithPipe = false
			continue
		}
		if s[i] == '|' && !inCode {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			i++
			endedWithPipe = true
			continue
		}
		cur.WriteByte(s[i])
		i++
		endedWithPipe = false
	}
	if !endedWithPipe {
		cells = append(cells, strings.TrimSpace(cur.String()))
	}
	return cells
}
