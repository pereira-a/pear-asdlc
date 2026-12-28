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
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var blocks []Block
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}
		if ch, n, ok := fenceStart(line); ok {
			i++
			var code []string
			for i < len(lines) && !fenceEnd(lines[i], ch, n) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			blocks = append(blocks, Block{Kind: KindCode, Text: strings.Join(code, "\n")})
			continue
		}
		if isTableStart(lines, i) {
			columns := parseTableRow(lines[i])
			i += 2
			var rows [][]string
			for i < len(lines) && strings.HasPrefix(lines[i], "|") {
				rows = append(rows, parseTableRow(lines[i]))
				i++
			}
			blocks = append(blocks, Block{Kind: KindTable, Columns: columns, Rows: rows})
			continue
		}
		if level, heading, ok := headingLine(line); ok {
			blocks = append(blocks, Block{Kind: KindHeading, Level: level, Text: heading})
			i++
			continue
		}
		if level, marker, itemText, ok := listItem(line); ok {
			parts := []string{itemText}
			i++
			for i < len(lines) && isContinuation(lines, i) {
				parts = append(parts, strings.TrimSpace(lines[i]))
				i++
			}
			blocks = append(blocks, Block{
				Kind: KindListItem, Text: strings.Join(parts, " "), Level: level, Marker: marker,
			})
			continue
		}
		parts := []string{strings.TrimSpace(line)}
		i++
		for i < len(lines) && isContinuation(lines, i) {
			parts = append(parts, strings.TrimSpace(lines[i]))
			i++
		}
		blocks = append(blocks, Block{Kind: KindParagraph, Text: strings.Join(parts, " ")})
	}
	return blocks
}

// Intro returns the text above the first heading of level 3 or more, and the
// text of the headings at that level.
func Intro(text string) (intro string, headings []string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	first := -1
	firstLevel := 0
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
		level, _, ok := headingLine(line)
		if ok && level >= 3 {
			first = i
			firstLevel = level
			break
		}
	}
	if first < 0 {
		return strings.TrimSpace(text), nil
	}
	intro = strings.TrimSpace(strings.Join(lines[:first], "\n"))
	inFence = false
	for _, line := range lines[first:] {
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
		level, heading, ok := headingLine(line)
		if ok && level == firstLevel {
			headings = append(headings, heading)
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
