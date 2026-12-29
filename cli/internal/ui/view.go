package ui

import (
	"io"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// View writes a gate view to stdout in one write. It ends with an empty line.
func (p *Printer) View(v gateview.View) error {
	contentWidth := 0
	if p.terminal {
		width, _ := p.dimensions()
		contentWidth = width - 5
		if contentWidth < 1 {
			contentWidth = 1
		}
	}

	var lines []string
	if clean(v.Title) != "" {
		lines = append(lines, "  "+p.colored(styleBold, clean(v.Title)))
	}
	for i, line := range renderWrapped(v.Summary, needsMarker, "  ", contentWidth) {
		if line == "" {
			lines = append(lines, line)
			continue
		}
		prefix := "  "
		if i == 0 {
			prefix = needsMarker
		}
		lines = append(lines, prefix+p.colored(styleBold, strings.TrimPrefix(line, prefix)))
	}
	if v.Reason != "" {
		reasonLabel := "  " + p.colored(styleBold, "Reason:") + " "
		lines = append(lines, renderWrapped(v.Reason, reasonLabel, "          ", contentWidth)...)
	}
	for _, warning := range v.Warnings {
		warningLabel := "  " + p.colored(styleWarning, "Warning:") + " "
		lines = append(lines, renderWrapped(warning, warningLabel, "           ", contentWidth)...)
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
		artifactLabel := "  " + p.colored(styleBold, "Artifact:") + " "
		lines = append(lines, renderWrapped(v.Artifact, artifactLabel, "            ", contentWidth)...)
	}
	lines = append(lines, "")

	for i, line := range lines {
		lines[i] = p.colorViewLine(line)
	}
	_, err := io.WriteString(p.out, strings.Join(lines, "\n")+"\n")
	return err
}

// colorViewLine adds color to the marker at the start of a line in terminal mode.
func (p *Printer) colorViewLine(line string) string {
	if !p.terminal {
		return line
	}
	switch {
	case strings.HasPrefix(line, needsMarker):
		return p.colored(colorYellow, needsMarker) + strings.TrimPrefix(line, needsMarker)
	case strings.HasPrefix(line, agentMarker):
		return p.colored(colorMagenta, agentMarker) + strings.TrimPrefix(line, agentMarker)
	case line == strings.TrimRight(agentMarker, " "):
		return p.colored(colorMagenta, line)
	default:
		return line
	}
}

// renderGroup returns the lines of one group.
func (p *Printer) renderGroup(g gateview.Group, inNeeds bool, contentWidth int) []string {
	var lines []string
	title := clean(g.Title)
	if inNeeds {
		lines = append(lines, needsMarker+p.colored(styleNeedsTitle, title))
	} else {
		lines = append(lines, "  "+p.colored(styleMoreTitle, title))
	}
	if g.Problem != "" {
		problemLines := renderWrapped("pear cannot read this section. "+g.Problem, "  ", "  ", contentWidth)
		const sentence = "pear cannot read this section."
		if len(problemLines) > 0 {
			if idx := strings.Index(problemLines[0], sentence); idx >= 0 {
				problemLines[0] = problemLines[0][:idx] + p.colored(styleWarning, sentence) +
					problemLines[0][idx+len(sentence):]
			}
		}
		lines = append(lines, problemLines...)
		if g.Raw != "" {
			lines = append(lines, "  The original text:")
			for _, rawLine := range splitLines(clean(g.Raw)) {
				wrapped := wrapLines(rawLine, contentWidth)
				for _, line := range splitLines(wrapped) {
					lines = append(lines, agentMarker+line)
				}
			}
		}
		return lines
	}

	if g.Text != "" {
		lines = append(lines, renderProse(g.Text, g.Agent, contentWidth)...)
	}
	if len(g.Entries) > 0 {
		lines = append(lines, p.renderEntries(g.Entries, g.Agent, inNeeds, g.LongFields, contentWidth)...)
	}
	if g.Note != "" {
		lines = append(lines, renderWrapped(g.Note, "  ", "  ", contentWidth)...)
	}
	return lines
}

// renderProse returns the lines of group prose.
func renderProse(text string, agent bool, contentWidth int) []string {
	base := "    "
	if agent {
		base = agentMarker
	}
	if !agent {
		return renderWrapped(text, base, base, contentWidth)
	}
	blocks := markdown.Blocks(text)
	var lines []string
	prevList := false
	first := true
	for _, block := range blocks {
		isList := block.Kind == markdown.KindListItem ||
			(block.Kind == markdown.KindTable && len(block.Rows) > 0)
		if !first && (!prevList || !isList) {
			lines = append(lines, strings.TrimRight(base, " "))
		}
		switch block.Kind {
		case markdown.KindParagraph, markdown.KindHeading:
			lines = append(lines, renderWrapped(markdown.Plain(block.Text), base, base, contentWidth)...)
		case markdown.KindListItem:
			marker := block.Marker
			if marker == "" {
				marker = "-"
			}
			firstPrefix := base + marker + " "
			restPrefix := base + strings.Repeat(" ", ansi.StringWidth(marker)+1)
			lines = append(lines, renderWrapped(markdown.Plain(block.Text), firstPrefix, restPrefix, contentWidth)...)
		case markdown.KindCode:
			for _, codeLine := range splitLines(clean(block.Text)) {
				lines = append(lines, base+"  "+codeLine)
			}
		case markdown.KindTable:
			for _, row := range block.Rows {
				var parts []string
				if len(row) == len(block.Columns) {
					for i, cell := range row {
						column := markdown.Plain(block.Columns[i])
						parts = append(parts, column+": "+markdown.Plain(cell))
					}
				} else {
					for _, cell := range row {
						parts = append(parts, markdown.Plain(cell))
					}
				}
				if len(parts) == 0 {
					continue
				}
				firstPrefix := base + "- "
				restPrefix := base + "  "
				lines = append(lines, renderWrapped(strings.Join(parts, "; "), firstPrefix, restPrefix, contentWidth)...)
			}
		}
		prevList = isList
		first = false
	}
	return lines
}

// renderEntries returns the lines of the entries of a group.
func (p *Printer) renderEntries(entries []gateview.Entry, agent, inNeeds, longFields bool, contentWidth int) []string {
	idWidth := 0
	for _, entry := range entries {
		if width := ansi.StringWidth(clean(entry.ID)); width > idWidth {
			idWidth = width
		}
	}
	var lines []string
	for i, entry := range entries {
		if i > 0 && inNeeds {
			lines = append(lines, strings.TrimRight(agentMarker, " "))
		}
		lines = append(lines, p.renderEntry(entry, idWidth, agent, longFields, contentWidth)...)
	}
	return lines
}

// renderEntry returns the lines of one entry.
func (p *Printer) renderEntry(entry gateview.Entry, idWidth int, agent, longFields bool, contentWidth int) []string {
	base := "    "
	if agent {
		base = agentMarker
	}
	idText := clean(entry.ID)
	idPart := ""
	if idWidth > 0 {
		pad := idWidth - ansi.StringWidth(idText)
		if pad < 0 {
			pad = 0
		}
		styledID := idText
		if idText != "" {
			styledID = p.colored(styleBold, idText)
		}
		idPart = styledID + strings.Repeat(" ", pad) + "  "
	}
	text := entry.Text
	if agent {
		text = markdown.Plain(text)
	}
	text = strings.TrimSpace(clean(text))

	var lines []string
	if text != "" {
		lines = append(lines, renderEntryText(base, idPart, text, contentWidth)...)
	}
	if longFields {
		if text == "" && idPart != "" {
			lines = append(lines, base+strings.TrimRight(idPart, " "))
		}
		indent := ansi.StringWidth(idPart)
		for _, field := range entry.Fields {
			value := field.Text
			if agent {
				value = markdown.Plain(value)
			}
			value = strings.TrimSpace(clean(value))
			if value == "" {
				continue
			}
			lines = append(lines, p.renderLongField(base, indent, field.Label, value, contentWidth)...)
		}
		if len(lines) == 0 && idPart != "" {
			lines = append(lines, base+strings.TrimRight(idPart, " "))
		}
		return lines
	}

	labelWidth := 0
	for _, field := range entry.Fields {
		if width := ansi.StringWidth(clean(field.Label)); width > labelWidth {
			labelWidth = width
		}
	}
	firstFieldOnID := text == ""
	for i, field := range entry.Fields {
		value := field.Text
		if agent {
			value = markdown.Plain(value)
		}
		value = strings.TrimSpace(clean(value))
		if value == "" {
			continue
		}
		prefixBeforeLabel := strings.Repeat(" ", ansi.StringWidth(idPart))
		if firstFieldOnID && i == 0 {
			prefixBeforeLabel = idPart
		}
		lines = append(lines, p.renderField(base, prefixBeforeLabel, field.Label, labelWidth, value, contentWidth)...)
	}
	if len(lines) == 0 && idPart != "" {
		lines = append(lines, base+strings.TrimRight(idPart, " "))
	}
	return lines
}

// renderEntryText returns the lines of the text of an entry.
func renderEntryText(base, idPart, text string, contentWidth int) []string {
	indent := ansi.StringWidth(idPart)
	if contentWidth <= 0 {
		rawLines := splitLines(text)
		var lines []string
		for i, line := range rawLines {
			if i == 0 {
				lines = append(lines, base+idPart+line)
			} else {
				lines = append(lines, base+strings.Repeat(" ", indent)+line)
			}
		}
		return lines
	}
	available := contentWidth - indent
	if available < 20 {
		var lines []string
		if idPart != "" {
			lines = append(lines, strings.TrimRight(base+idPart, " "))
		}
		for _, line := range wrapWords(text, max(1, contentWidth-2)) {
			lines = append(lines, base+"  "+line)
		}
		return lines
	}
	wrapped := wrapWords(text, available)
	var lines []string
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, base+idPart+line)
		} else {
			lines = append(lines, base+strings.Repeat(" ", indent)+line)
		}
	}
	return lines
}

// renderLongField returns the lines of one field when its label is on its own line.
func (p *Printer) renderLongField(base string, indent int, label, text string, contentWidth int) []string {
	label = clean(label)
	styledLabel := label
	if label != "" {
		styledLabel = p.colored(styleLabel, label)
	}

	lines := []string{strings.TrimRight(base, " ")}
	indentText := strings.Repeat(" ", indent)
	if contentWidth > 0 && contentWidth-indent < 20 {
		indentText = "  "
		lines = append(lines, base+indentText+styledLabel)
		for _, line := range wrapWords(text, max(1, contentWidth-2)) {
			lines = append(lines, base+indentText+line)
		}
		return lines
	}
	lines = append(lines, base+indentText+styledLabel)
	if contentWidth <= 0 {
		for _, line := range splitLines(text) {
			lines = append(lines, base+indentText+line)
		}
		return lines
	}
	for _, line := range wrapWords(text, max(1, contentWidth-indent)) {
		lines = append(lines, base+indentText+line)
	}
	return lines
}

// renderField returns the lines of one field of an entry.
func (p *Printer) renderField(base, prefixBeforeLabel, label string, labelWidth int, text string, contentWidth int) []string {
	label = clean(label)
	pad := labelWidth - ansi.StringWidth(label)
	if pad < 0 {
		pad = 0
	}
	styledLabel := label
	if label != "" {
		styledLabel = p.colored(styleLabel, label)
	}
	labelPart := prefixBeforeLabel + styledLabel + strings.Repeat(" ", pad) + "  "
	indent := ansi.StringWidth(labelPart)
	if contentWidth <= 0 {
		rawLines := splitLines(text)
		var lines []string
		for i, line := range rawLines {
			if i == 0 {
				lines = append(lines, base+labelPart+line)
			} else {
				lines = append(lines, base+strings.Repeat(" ", indent)+line)
			}
		}
		return lines
	}
	available := contentWidth - indent
	if available < 20 {
		lines := []string{strings.TrimRight(base+labelPart, " ")}
		for _, line := range wrapWords(text, max(1, contentWidth-2)) {
			lines = append(lines, base+"  "+line)
		}
		return lines
	}
	wrapped := wrapWords(text, available)
	var lines []string
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, base+labelPart+line)
		} else {
			lines = append(lines, base+strings.Repeat(" ", indent)+line)
		}
	}
	return lines
}

// renderWrapped returns the lines of text with a prefix and optional wrap.
func renderWrapped(text, firstPrefix, restPrefix string, contentWidth int) []string {
	text = clean(text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if contentWidth <= 0 {
		rawLines := splitLines(text)
		var lines []string
		for i, line := range rawLines {
			if line == "" {
				lines = append(lines, "")
				continue
			}
			if i == 0 {
				lines = append(lines, firstPrefix+line)
			} else {
				lines = append(lines, restPrefix+line)
			}
		}
		return lines
	}
	available := contentWidth - max(0, ansi.StringWidth(firstPrefix)-4)
	if available < 1 {
		available = 1
	}
	wrapped := wrapWords(text, available)
	var lines []string
	for i, line := range wrapped {
		if line == "" {
			lines = append(lines, "")
			continue
		}
		if i == 0 {
			lines = append(lines, firstPrefix+line)
		} else {
			lines = append(lines, restPrefix+line)
		}
	}
	return lines
}
