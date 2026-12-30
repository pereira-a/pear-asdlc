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
		lines = append(lines, p.renderEntries(g.Entries, g.Agent, inNeeds, g.LongFields, contentWidth)...)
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
			lines = append(lines, p.agentMark())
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
			lines = append(lines, p.agentMark())
		}
		lines = append(lines, p.renderEntry(entry, idWidth, agent, longFields, contentWidth)...)
	}
	return lines
}

// renderEntry returns the lines of one entry.
func (p *Printer) renderEntry(entry gateview.Entry, idWidth int, agent, longFields bool, contentWidth int) []string {
	base := "    "
	if agent {
		base = p.agentBase()
	}
	idText := clean(entry.ID)
	idPart := ""
	if idWidth > 0 {
		pad := max(idWidth-ansi.StringWidth(idText), 0)
		styledID := idText
		if idText != "" {
			styledID = p.styled(p.styles.bold, idText)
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
				styledLabel = p.styled(p.styles.label, label)
			}
			indentText := strings.Repeat(" ", indent)
			if contentWidth > 0 && contentWidth-indent < minColumns {
				indentText = "  "
			}
			separator := ""
			if agent {
				separator = p.agentMark()
			}
			lines = append(lines, separator)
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
	if len(lines) == 0 && idPart != "" {
		lines = append(lines, base+strings.TrimRight(idPart, " "))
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
