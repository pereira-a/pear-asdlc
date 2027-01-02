package tui

import (
	"strings"

	"charm.land/glamour/v2"
	gem "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// maxProseWidth is the widest text that the TUI shows.
const maxProseWidth = 100

// prose renders Markdown text with Glamour and reuses the results.
type prose struct {
	styles    map[int]*glamour.TermRenderer
	cache     map[proseKey][]string
	withColor bool
}

// proseKey identifies one rendered text.
type proseKey struct {
	text  string
	width int
	cell  bool
}

// newProse returns a prose renderer with or without color.
func newProse(color bool) *prose {
	return &prose{
		styles:    map[int]*glamour.TermRenderer{},
		cache:     map[proseKey][]string{},
		withColor: color,
	}
}

// block renders Markdown text as lines.
func (p *prose) block(text string, width int) []string {
	return p.lines(text, width, false)
}

// cell renders the Markdown of one table cell as lines.
func (p *prose) cell(text string, width int) []string {
	return p.lines(text, width, true)
}

// lines renders text with the escape rule of a block or a cell.
func (p *prose) lines(text string, width int, cell bool) []string {
	width = min(max(width, 1), maxProseWidth)
	key := proseKey{text: text, width: width, cell: cell}
	if lines, ok := p.cache[key]; ok {
		return lines
	}
	lines := p.render(text, width, cell)
	p.cache[key] = lines
	return lines
}

// render cleans, escapes and renders one text.
func (p *prose) render(text string, width int, cell bool) []string {
	text = cleanText(text)
	if cell {
		text = markdown.EscapeCell(text)
	} else {
		text = markdown.EscapeCellPipes(text)
	}
	text = markdown.EscapeLinkDefinitions(text)
	text = markdown.EscapeHTML(text)
	renderer := p.renderer(width)
	out, err := renderer.Render(text)
	if err != nil {
		return trimRendered(markdown.Plain(text))
	}
	return trimRendered(removeOSC(out))
}

// renderer returns the Glamour renderer for a width.
func (p *prose) renderer(width int) *glamour.TermRenderer {
	if r, ok := p.styles[width]; ok {
		return r
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithWordWrap(width),
		glamour.WithStyles(proseStyle(p.withColor)),
	)
	if err != nil {
		r, _ = glamour.NewTermRenderer(glamour.WithWordWrap(width))
	}
	p.styles[width] = r
	return r
}

// removeOSC removes OSC sequences, including the OSC 8 links that Glamour adds.
func removeOSC(text string) string {
	var b strings.Builder
	for i := 0; i < len(text); {
		if text[i] == 0x1b && i+1 < len(text) && text[i+1] == ']' {
			end := i + 2
			for end < len(text) {
				if text[end] == 0x07 {
					end++
					break
				}
				if text[end] == 0x1b && end+1 < len(text) && text[end+1] == '\\' {
					end += 2
					break
				}
				end++
			}
			i = end
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

// trimRendered trims the spaces at the end of each line and the empty lines at
// the start and the end.
func trimRendered(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[0])) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

// proseStyle returns the Glamour style of the TUI. Colors are only the 16
// terminal colors, and no color is set without color.
func proseStyle(color bool) gem.StyleConfig {
	bold := true
	italic := true
	cfg := gem.StyleConfig{
		Document: gem.StyleBlock{
			StylePrimitive: gem.StylePrimitive{},
		},
		Paragraph: gem.StyleBlock{
			StylePrimitive: gem.StylePrimitive{},
		},
		List: gem.StyleList{
			LevelIndent: 2,
		},
		Heading: gem.StyleBlock{
			StylePrimitive: gem.StylePrimitive{Bold: &bold, BlockSuffix: "\n"},
		},
		Strong: gem.StylePrimitive{Bold: &bold},
		Emph:   gem.StylePrimitive{Italic: &italic},
		Item:   gem.StylePrimitive{BlockPrefix: "- "},
		Enumeration: gem.StylePrimitive{
			BlockPrefix: ". ",
		},
		Task: gem.StyleTask{
			Ticked:   "[x] ",
			Unticked: "[ ] ",
		},
		Code: gem.StyleBlock{StylePrimitive: gem.StylePrimitive{}},
		CodeBlock: gem.StyleCodeBlock{
			StyleBlock: gem.StyleBlock{StylePrimitive: gem.StylePrimitive{}},
		},
		Link:     gem.StylePrimitive{},
		LinkText: gem.StylePrimitive{},
		Table: gem.StyleTable{
			CenterSeparator: new("|"),
			ColumnSeparator: new("|"),
			RowSeparator:    new("-"),
		},
	}
	if color {
		cyan := "6"
		cfg.Code.Color = &cyan
		cfg.CodeBlock.Color = &cyan
	}
	return cfg
}
