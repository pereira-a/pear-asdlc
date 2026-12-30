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
		lines = append(lines, "  "+p.colored(styleBold, clean(v.Title)))
	}
	for i, line := range hanging(needsMarker, "  ", v.Summary, contentWidth) {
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
		lines = append(lines, hanging(reasonLabel, "          ", v.Reason, contentWidth)...)
	}
	for _, warning := range v.Warnings {
		warningLabel := "  " + p.colored(styleWarning, "Warning:") + " "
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
		artifactLabel := "  " + p.colored(styleBold, "Artifact:") + " "
		lines = append(lines, hanging(artifactLabel, "            ", v.Artifact, contentWidth)...)
	}
	lines = append(lines, "")

	for i, line := range lines {
		lines[i] = p.colorViewLine(line)
	}
	p.write(p.out, strings.Join(lines, "\n")+"\n")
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
		problemLines := hanging("  ", "  ", "pear cannot read this section. "+g.Problem, contentWidth)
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
		lines = append(lines, hanging("  ", "  ", g.Note, contentWidth)...)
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
		return hanging(base, base, text, contentWidth)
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
			lines = append(lines, hanging(base, base, markdown.Plain(block.Text), contentWidth)...)
		case markdown.KindListItem:
			marker := block.Marker
			if marker == "" {
				marker = "-"
			}
			firstPrefix := base + marker + " "
			restPrefix := base + strings.Repeat(" ", ansi.StringWidth(marker)+1)
			lines = append(lines, hanging(firstPrefix, restPrefix, markdown.Plain(block.Text), contentWidth)...)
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
				lines = append(lines, hanging(firstPrefix, restPrefix, strings.Join(parts, "; "), contentWidth)...)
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
		pad := max(idWidth-ansi.StringWidth(idText), 0)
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
		indent := ansi.StringWidth(idPart)
		if contentWidth > 0 && contentWidth-indent < minColumns {
			if idPart != "" {
				lines = append(lines, strings.TrimRight(base+idPart, " "))
			}
			lines = append(lines, hanging(base+"  ", base+"  ", text, contentWidth)...)
		} else {
			lines = append(lines, hanging(base+idPart, base+strings.Repeat(" ", indent), text, contentWidth)...)
		}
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
			label := clean(field.Label)
			styledLabel := label
			if label != "" {
				styledLabel = p.colored(styleLabel, label)
			}
			indentText := strings.Repeat(" ", indent)
			if contentWidth > 0 && contentWidth-indent < minColumns {
				indentText = "  "
			}
			lines = append(lines, strings.TrimRight(base, " "))
			lines = append(lines, base+indentText+styledLabel)
			lines = append(lines, hanging(base+indentText, base+indentText, value, contentWidth)...)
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
		label := clean(field.Label)
		pad := max(labelWidth-ansi.StringWidth(label), 0)
		styledLabel := label
		if label != "" {
			styledLabel = p.colored(styleLabel, label)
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
	if len(lines) == 0 && idPart != "" {
		lines = append(lines, base+strings.TrimRight(idPart, " "))
	}
	return lines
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
