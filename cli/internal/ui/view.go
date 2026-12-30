package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// minColumns is the width of text below which a long prefix moves to its own line.
const minColumns = 20

// View writes a gate view to stdout in one write. It ends with an empty line.
func (p *Printer) View(v gateview.View) {
	contentWidth := 0
	if p.terminal {
		width, _ := p.dimensions()
		contentWidth = max(width-5, 1)
	}

	var lines []string
	if clean(v.Title) != "" {
		lines = append(lines, "  "+p.styled(p.styles.bold, clean(v.Title)))
	}
	for i, line := range hanging("", "", v.Summary, contentWidth) {
		if line == "" {
			lines = append(lines, line)
			continue
		}
		prefix := "  "
		if i == 0 {
			prefix = p.styled(p.styles.yellow, needsMarker)
		}
		lines = append(lines, prefix+p.styled(p.styles.bold, line))
	}
	if v.Reason != "" {
		reasonLabel := "  " + p.styled(p.styles.bold, "Reason:") + " "
		lines = append(lines, hanging(reasonLabel, "          ", v.Reason, contentWidth)...)
	}
	for _, warning := range v.Warnings {
		warningLabel := "  " + p.styled(p.styles.warning, "Warning:") + " "
		lines = append(lines, hanging(warningLabel, "           ", warning, contentWidth)...)
	}
	for _, group := range v.Fields {
		lines = append(lines, "")
		lines = append(lines, p.renderGroup(group, false, contentWidth)...)
	}
	for _, group := range v.Needs {
		lines = append(lines, "")
		lines = append(lines, p.renderGroup(group, true, contentWidth)...)
	}
	for _, group := range v.More {
		lines = append(lines, "")
		lines = append(lines, p.renderGroup(group, false, contentWidth)...)
	}
	if v.Artifact != "" {
		lines = append(lines, "")
		artifactLabel := "  " + p.styled(p.styles.bold, "Artifact:") + " "
		lines = append(lines, hanging(artifactLabel, "            ", v.Artifact, contentWidth)...)
	}
	lines = append(lines, "")

	p.write(p.out, strings.Join(lines, "\n")+"\n")
}

// renderGroup returns the lines of one group.
func (p *Printer) renderGroup(g gateview.Group, inNeeds bool, contentWidth int) []string {
	var lines []string
	title := clean(g.Title)
	if inNeeds {
		lines = append(lines, p.styled(p.styles.yellow, needsMarker)+p.styledTitle(title))
	} else {
		lines = append(lines, "  "+p.styled(p.styles.moreTitle, title))
	}
	if g.Problem != "" {
		const sentence = "pear cannot read this section."
		problemLines := hanging("  ", "  ", sentence+" "+g.Problem, contentWidth)
		if len(problemLines) > 0 {
			if rest, ok := strings.CutPrefix(problemLines[0], "  "+sentence); ok {
				problemLines[0] = "  " + p.styled(p.styles.warning, sentence) + rest
			}
		}
		lines = append(lines, problemLines...)
		if g.Raw != "" {
			lines = append(lines, "  The original text:")
			for _, rawLine := range splitLines(clean(g.Raw)) {
				wrapped := wrapLines(rawLine, contentWidth)
				for _, line := range splitLines(wrapped) {
					lines = append(lines, p.agentBase()+line)
				}
			}
		}
		return lines
	}

	if g.Text != "" {
		lines = append(lines, p.renderProse(g.Text, g.Agent, contentWidth)...)
	}
	if len(g.Entries) > 0 {
		layout := entryLayout{agent: g.Agent, longFields: g.LongFields}
		lines = append(lines, p.renderEntries(g.Entries, layout, inNeeds, contentWidth)...)
	}
	if g.Note != "" {
		lines = append(lines, hanging("  ", "  ", g.Note, contentWidth)...)
	}
	return lines
}

// renderProse returns the lines of group prose.
func (p *Printer) renderProse(text string, agent bool, contentWidth int) []string {
	base := "    "
	if agent {
		base = p.agentBase()
	} else {
		return hanging(base, base, text, contentWidth)
	}
	var lines []string
	prevList := false
	first := true
	for _, block := range markdown.Blocks(text) {
		isList := isListBlock(block)
		if !first && (!prevList || !isList) {
			lines = append(lines, p.agentMark())
		}
		lines = append(lines, proseBlock(block, base, contentWidth)...)
		prevList = isList
		first = false
	}
	return lines
}

// isListBlock reports whether a block is a list item or a table row group.
func isListBlock(block markdown.Block) bool {
	return block.Kind == markdown.KindListItem ||
		(block.Kind == markdown.KindTable && len(block.Rows) > 0)
}

// proseBlock returns the lines of one Markdown block.
func proseBlock(block markdown.Block, base string, contentWidth int) []string {
	switch block.Kind {
	case markdown.KindParagraph, markdown.KindHeading:
		return hanging(base, base, markdown.Plain(block.Text), contentWidth)
	case markdown.KindListItem:
		return proseListItem(block, base, contentWidth)
	case markdown.KindCode:
		return proseCode(block.Text, base)
	case markdown.KindTable:
		return proseTable(block, base, contentWidth)
	default:
		return nil
	}
}

// proseListItem returns the lines of one list item.
func proseListItem(block markdown.Block, base string, contentWidth int) []string {
	marker := block.Marker
	if marker == "" {
		marker = "-"
	}
	firstPrefix := base + marker + " "
	restPrefix := base + strings.Repeat(" ", ansi.StringWidth(marker)+1)
	return hanging(firstPrefix, restPrefix, markdown.Plain(block.Text), contentWidth)
}

// proseCode returns the lines of a code block.
func proseCode(text, base string) []string {
	var lines []string
	for _, codeLine := range splitLines(clean(text)) {
		lines = append(lines, base+"  "+codeLine)
	}
	return lines
}

// proseTable returns the lines of the rows of a table block.
func proseTable(block markdown.Block, base string, contentWidth int) []string {
	var lines []string
	for _, row := range block.Rows {
		parts := tableRowParts(block.Columns, row)
		if len(parts) == 0 {
			continue
		}
		lines = append(lines, hanging(base+"- ", base+"  ", strings.Join(parts, "; "), contentWidth)...)
	}
	return lines
}

// tableRowParts returns the "column: cell" parts of one table row.
func tableRowParts(columns, row []string) []string {
	var parts []string
	if len(row) == len(columns) {
		for i, cell := range row {
			parts = append(parts, markdown.Plain(columns[i])+": "+markdown.Plain(cell))
		}
		return parts
	}
	for _, cell := range row {
		parts = append(parts, markdown.Plain(cell))
	}
	return parts
}

// entryLayout says how an entry is shown. An agent entry uses the agent marker
// and renders its markdown. Long fields put each field label on its own line.
type entryLayout struct {
	agent      bool
	longFields bool
}

// renderEntries returns the lines of the entries of a group.
func (p *Printer) renderEntries(entries []gateview.Entry, layout entryLayout, inNeeds bool, contentWidth int) []string {
	idWidth := 0
	for _, entry := range entries {
		if width := ansi.StringWidth(clean(entry.ID)); width > idWidth {
			idWidth = width
		}
	}
	var lines []string
	for i, entry := range entries {
		if i > 0 && inNeeds {
			lines = append(lines, p.agentMark())
		}
		lines = append(lines, p.renderEntry(entry, idWidth, layout, contentWidth)...)
	}
	return lines
}

// entryValue cleans the text of an entry or field and renders agent markdown.
func entryValue(text string, agent bool) string {
	if agent {
		text = markdown.Plain(text)
	}
	return strings.TrimSpace(clean(text))
}

// entryID returns the padded and styled ID part of an entry.
func (p *Printer) entryID(id string, idWidth int) string {
	if idWidth == 0 {
		return ""
	}
	idText := clean(id)
	pad := max(idWidth-ansi.StringWidth(idText), 0)
	styledID := idText
	if idText != "" {
		styledID = p.styled(p.styles.bold, idText)
	}
	return styledID + strings.Repeat(" ", pad) + "  "
}

// renderEntry returns the lines of one entry.
func (p *Printer) renderEntry(entry gateview.Entry, idWidth int, layout entryLayout, contentWidth int) []string {
	base := "    "
	if layout.agent {
		base = p.agentBase()
	}
	idPart := p.entryID(entry.ID, idWidth)
	text := entryValue(entry.Text, layout.agent)
	var lines []string
	if text != "" {
		lines = append(lines, p.entryTextLines(base, idPart, text, contentWidth)...)
	}
	if layout.longFields {
		if text == "" && idPart != "" {
			lines = append(lines, base+strings.TrimRight(idPart, " "))
		}
		lines = append(lines, p.longFieldLines(entry.Fields, base, idPart, layout, contentWidth)...)
		if len(lines) == 0 && idPart != "" {
			lines = append(lines, base+strings.TrimRight(idPart, " "))
		}
		return lines
	}
	lines = append(lines, p.inlineFieldLines(entry.Fields, base, idPart, layout, text == "", contentWidth)...)
	if len(lines) == 0 && idPart != "" {
		lines = append(lines, base+strings.TrimRight(idPart, " "))
	}
	return lines
}

// entryTextLines returns the lines of the text of an entry.
func (p *Printer) entryTextLines(base, idPart, text string, contentWidth int) []string {
	indent := ansi.StringWidth(idPart)
	if contentWidth > 0 && contentWidth-indent < minColumns {
		var lines []string
		if idPart != "" {
			lines = append(lines, strings.TrimRight(base+idPart, " "))
		}
		return append(lines, hanging(base+"  ", base+"  ", text, contentWidth)...)
	}
	return hanging(base+idPart, base+strings.Repeat(" ", indent), text, contentWidth)
}

// longFieldLines returns the lines of the fields whose labels are on their own lines.
func (p *Printer) longFieldLines(fields []gateview.Field, base, idPart string, layout entryLayout, contentWidth int) []string {
	indent := ansi.StringWidth(idPart)
	var lines []string
	for _, field := range fields {
		value := entryValue(field.Text, layout.agent)
		if value == "" {
			continue
		}
		label := clean(field.Label)
		styledLabel := label
		if label != "" {
			styledLabel = p.styled(p.styles.label, label)
		}
		indentText := strings.Repeat(" ", indent)
		if contentWidth > 0 && contentWidth-indent < minColumns {
			indentText = "  "
		}
		separator := ""
		if layout.agent {
			separator = p.agentMark()
		}
		lines = append(lines, separator)
		lines = append(lines, base+indentText+styledLabel)
		lines = append(lines, hanging(base+indentText, base+indentText, value, contentWidth)...)
	}
	return lines
}

// inlineFieldLines returns the lines of the fields that share the line of the entry.
func (p *Printer) inlineFieldLines(fields []gateview.Field, base, idPart string, layout entryLayout, firstFieldOnID bool, contentWidth int) []string {
	labelWidth := 0
	for _, field := range fields {
		if width := ansi.StringWidth(clean(field.Label)); width > labelWidth {
			labelWidth = width
		}
	}
	var lines []string
	for i, field := range fields {
		value := entryValue(field.Text, layout.agent)
		if value == "" {
			continue
		}
		prefixBeforeLabel := strings.Repeat(" ", ansi.StringWidth(idPart))
		if firstFieldOnID && i == 0 {
			prefixBeforeLabel = idPart
		}
		label := clean(field.Label)
		pad := max(labelWidth-ansi.StringWidth(label), 0)
		styledLabel := label
		if label != "" {
			styledLabel = p.styled(p.styles.label, label)
		}
		labelPart := prefixBeforeLabel + styledLabel + strings.Repeat(" ", pad) + "  "
		indent := ansi.StringWidth(labelPart)
		if contentWidth > 0 && contentWidth-indent < minColumns {
			lines = append(lines, strings.TrimRight(base+labelPart, " "))
			lines = append(lines, hanging(base+"  ", base+"  ", value, contentWidth)...)
		} else {
			lines = append(lines, hanging(base+labelPart, base+strings.Repeat(" ", indent), value, contentWidth)...)
		}
	}
	return lines
}

// agentBase returns the agent marker styled for an agent line.
func (p *Printer) agentBase() string {
	return p.styled(p.styles.magenta, agentMarker)
}

// agentMark returns the agent marker without its last space, for a separator line.
func (p *Printer) agentMark() string {
	return p.styled(p.styles.magenta, strings.TrimRight(agentMarker, " "))
}

// hanging returns the lines of text with first before the first line and rest
// before the other lines. Width 0 means no wrap.
func hanging(first, rest, text string, width int) []string {
	text = clean(text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if width <= 0 {
		var lines []string
		for i, line := range splitLines(text) {
			if line == "" {
				lines = append(lines, "")
				continue
			}
			if i == 0 {
				lines = append(lines, first+line)
			} else {
				lines = append(lines, rest+line)
			}
		}
		return lines
	}
	available := max(width-max(0, ansi.StringWidth(first)-4), 1)
	wrapped := wrapWords(text, available)
	var lines []string
	for i, line := range wrapped {
		if line == "" {
			lines = append(lines, "")
			continue
		}
		if i == 0 {
			lines = append(lines, first+line)
		} else {
			lines = append(lines, rest+line)
		}
	}
	return lines
}
