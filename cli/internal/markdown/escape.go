package markdown

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
)

// htmlParser reads raw HTML and HTML blocks with the extensions that artifact
// text uses.
var htmlParser = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))

// EscapeHTML puts a backslash before each < that starts HTML. Code stays as it
// is, and the three line break tags stay HTML because Glamour makes them a line
// break. It repeats because escaping one tag can turn an HTML block into a
// paragraph with more tags.
func EscapeHTML(text string) string {
	for {
		offsets := htmlOffsets(text)
		if len(offsets) == 0 {
			return text
		}
		for _, at := range slices.Backward(offsets) {
			text = text[:at] + `\` + text[at:]
		}
	}
}

// htmlOffsets returns the start offsets of the HTML tags that need a backslash.
func htmlOffsets(text string) []int {
	source := []byte(text)
	root := htmlParser.Parser().Parse(gtext.NewReader(source))
	var offsets []int
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var start int
		var raw string
		switch n := node.(type) {
		case *ast.RawHTML:
			start, raw = rawHTML(n, source)
			start += angleOffset(source, start)
		case *ast.HTMLBlock:
			start, raw = htmlBlock(n, source)
			start += angleOffset(source, start)
		default:
			return ast.WalkContinue, nil
		}
		if start >= 0 && !isLineBreakTag(raw) {
			offsets = append(offsets, start)
		}
		return ast.WalkContinue, nil
	})
	slices.Sort(offsets)
	return slices.Compact(offsets)
}

// angleOffset returns the offset of the first < at or after start.
func angleOffset(source []byte, start int) int {
	if start < 0 || start >= len(source) {
		return 0
	}
	if at := bytes.IndexByte(source[start:], '<'); at > 0 {
		return at
	}
	return 0
}

// EscapeLinkDefinitions puts a backslash before the [ of each link definition,
// so that Markdown keeps the text instead of using it as a definition.
func EscapeLinkDefinitions(text string) string {
	for {
		source := []byte(text)
		root := htmlParser.Parser().Parse(gtext.NewReader(source))
		var offsets []int
		_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			definition, ok := node.(*ast.LinkReferenceDefinition)
			if !ok || definition.Lines().Len() == 0 {
				return ast.WalkContinue, nil
			}
			first := definition.Lines().At(0)
			raw := first.Value(source)
			if at := bytes.IndexByte(raw, '['); at >= 0 {
				offsets = append(offsets, first.Start+at)
			}
			return ast.WalkContinue, nil
		})
		if len(offsets) == 0 {
			return text
		}
		slices.Sort(offsets)
		offsets = slices.Compact(offsets)
		for _, at := range slices.Backward(offsets) {
			text = text[:at] + `\` + text[at:]
		}
	}
}

// rawHTML returns the start offset and the text of a raw HTML node.
func rawHTML(node *ast.RawHTML, source []byte) (int, string) {
	if node.Segments == nil || node.Segments.Len() == 0 {
		return -1, ""
	}
	first := node.Segments.At(0)
	var b bytes.Buffer
	for i := range node.Segments.Len() {
		segment := node.Segments.At(i)
		b.Write(segment.Value(source))
	}
	return first.Start, b.String()
}

// htmlBlock returns the start offset and the text of an HTML block.
func htmlBlock(node *ast.HTMLBlock, source []byte) (int, string) {
	if node.Lines().Len() == 0 {
		return -1, ""
	}
	first := node.Lines().At(0)
	var b bytes.Buffer
	for i := range node.Lines().Len() {
		segment := node.Lines().At(i)
		b.Write(segment.Value(source))
	}
	if node.HasClosure() {
		b.Write(node.ClosureLine.Value(source))
	}
	return first.Start, b.String()
}

// isLineBreakTag reports whether text is one of the line break tags that
// Glamour turns into a new line.
func isLineBreakTag(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "<br>", "<br/>", "<br />":
		return true
	}
	return false
}

// escapeCellLine matches a line start that Markdown would read as a block.
// The groups from 2 on hold the character that has to be escaped.
var escapeCellLine = regexp.MustCompile(
	`^[ \t]{0,3}(#{1,6})(?:[ \t]|$)` + // heading
		`|^[ \t]{0,3}(>)(?:[ \t]|$)` + // quote
		`|^[ \t]{0,3}([-+*])(?:[ \t]|$)` + // list item
		`|^[ \t]{0,3}[0-9]+([.)])(?:[ \t]|$)` + // ordered list item
		`|^[ \t]{0,3}(-{3,})[ \t]*$` + // thematic break
		`|^[ \t]{0,3}(\*{3,})[ \t]*$` +
		`|^[ \t]{0,3}(_{3,})[ \t]*$` +
		`|^[ \t]{0,3}(\[[^\]]+\]:)` + // link definition
		"|^[ \t]{0,3}(~{3,})" + // code fence
		"|^[ \t]{0,3}(`{3,})[^`]*$")

// EscapeCell puts a backslash before a start that Markdown would read as a
// block in a table cell.
func EscapeCell(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = escapeCellStart(line)
	}
	return strings.Join(lines, "\n")
}

// escapeCellStart escapes one line of a table cell when it starts a block.
func escapeCellStart(line string) string {
	m := escapeCellLine.FindStringSubmatchIndex(line)
	if m == nil {
		return line
	}
	at := escapeIndex(m)
	if at < 0 || at >= len(line) {
		return line
	}
	return line[:at] + `\` + line[at:]
}

// escapeIndex returns the byte index of the character to escape in a match.
func escapeIndex(m []int) int {
	for group := 1; group < len(m)/2; group++ {
		if start := m[2*group]; start >= 0 {
			return start
		}
	}
	return -1
}

// KeepTableCells rewrites the rows of every table so that Glamour shows all of
// their text. A pipe that pear reads as text, such as one in a code span, gets a
// backslash, and the cells that a row has too many become part of its last cell.
// Without this, Glamour drops the end of such a row.
func KeepTableCells(text string) string {
	// The same parser as for the HTML: unlike parse, it reads tables in quotes.
	source := []byte(text)
	root := htmlParser.Parser().Parse(gtext.NewReader(source))
	var b strings.Builder
	cursor := 0
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		row, ok := node.(*east.TableRow)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		// The position of a row is after the markers of its list or quote.
		start, end := row.Pos(), lineEnd(source, row.Pos())
		cells := rowCells(source[start:end])
		if columns := len(row.Alignments); len(cells) > columns {
			cells[columns-1] = strings.Join(cells[columns-1:], " | ")
			cells = cells[:columns]
		}
		for i, cell := range cells {
			cells[i] = strings.ReplaceAll(cell, "|", `\|`)
		}
		b.Write(source[cursor:start])
		b.WriteString("| " + strings.Join(cells, " | ") + " |")
		cursor = end
		return ast.WalkSkipChildren, nil
	})
	b.Write(source[cursor:])
	return b.String()
}
