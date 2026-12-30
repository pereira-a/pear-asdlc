package artifact

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// Item is one row of a contract table, or one phase with its steps.
type Item struct {
	ID     string            // first cell without its remark, or ""
	Remark string            // remark of the first cell, for example "decided"
	Fields map[string]string // Markdown text of each contract column after the first
	Items  []Item            // steps of a phase
}

// Value returns the value and the remark of a column.
func (i Item) Value(column string) (value, remark string) {
	raw, ok := i.Fields[column]
	if !ok {
		return "", ""
	}
	return splitValue(raw)
}

// Decided reports whether a decision is already made.
func (i Item) Decided() bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(i.Remark)), "decided") {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(i.Fields["Proposal"]), "Decided:")
}

// Resolved reports whether a question is resolved.
func (i Item) Resolved() bool {
	_, remark := i.Value("Blocking")
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(remark)), "resolved")
}

// ItemSection is the items of one contract section.
type ItemSection struct {
	File    string
	Heading string
	Items   []Item
	Problem string // why pear cannot read the section, or ""
	Raw     string // original text of the section when Problem is not ""
}

// contract is the shape of one contract section.
type contract struct {
	file    string
	columns []string
	values  map[string][]string
}

// contractOf returns the contract of a section heading.
func contractOf(heading string) (contract, bool) {
	switch heading {
	case "Dependencies and blockers":
		return contract{
			file: "ingest.md", columns: []string{"ID", "Depends on", "Status", "Blocking"},
			values: map[string][]string{"Blocking": {"yes", "no"}},
		}, true
	case "Open questions":
		return contract{
			file: "ingest.md", columns: []string{"ID", "Question", "Blocking", "Who can answer"},
			values: map[string][]string{"Blocking": {"yes", "no"}},
		}, true
	case "Assumptions":
		return contract{file: "ingest.md", columns: []string{"ID", "Assumption", "Risk if wrong"}}, true
	case "Assumptions check":
		return contract{
			file: "research.md", columns: []string{"Ingest ID", "Status", "Evidence"},
			values: map[string][]string{"Status": {"confirmed", "contradicted", "unverified"}},
		}, true
	case "Decisions for review":
		return contract{file: "plan.md", columns: []string{"ID", "Decision", "Proposal", "Reason"}}, true
	case "Phases and steps":
		return contract{file: "plan.md", columns: []string{"Step", "Instruction"}}, true
	case "Not planned":
		return contract{file: "plan.md", columns: []string{"Item", "Reason"}}, true
	case "Phase verification":
		return contract{file: "implement.md", columns: []string{"Phase", "Command", "Result"}}, true
	case "Gate":
		return contract{file: "implement.md", columns: []string{"Check", "Command", "Exit code", "Result"}}, true
	case "Deviations":
		return contract{file: "implement.md", columns: []string{"ID", "Step", "What happened", "Needed"}}, true
	case "Acceptance criteria":
		return contract{
			file: "verify.md", columns: []string{"AC", "Verdict", "Notes"},
			values: map[string][]string{"Verdict": {"met", "partial", "not met", "gone", "not gone"}},
		}, true
	case "Findings":
		return contract{
			file: "verify.md", columns: []string{"ID", "Severity", "Finding", "Evidence", "Returns to"},
			values: map[string][]string{"Severity": {"blocker", "note"}},
		}, true
	case "Needs attention":
		return contract{file: "pr.md", columns: []string{"ID", "Item", "Needed"}}, true
	default:
		return contract{}, false
	}
}

// Items reads the contract items of a section.
func (d *Document) Items(heading string) ItemSection {
	file := "unknown.md"
	if d != nil {
		file = d.file
	}
	section := ItemSection{File: file, Heading: heading}
	if d == nil || !d.exists {
		section.Problem = file + " does not exist"
		return section
	}
	text, problem := d.Text(heading)
	if problem != "" {
		section.Problem = problem
		return section
	}
	if isNoneText(text) {
		return section
	}
	if heading == "Phases and steps" {
		return d.itemsPhases(text, section)
	}
	c, ok := contractOf(heading)
	if !ok {
		return section
	}
	blocks := markdown.Blocks(text)
	found := false
	for _, block := range blocks {
		if block.Kind != markdown.KindTable || !hasColumns(block.Columns, c.columns) {
			continue
		}
		found = true
		items, itemProblem := parseItemTable(block, c, file, heading)
		if itemProblem != "" {
			section.Problem = itemProblem
			section.Raw = text
			return section
		}
		section.Items = append(section.Items, items...)
	}
	if !found {
		section.Problem = fmt.Sprintf(`%s: section %q: no table with the columns %s`,
			file, heading, strings.Join(c.columns, ", "))
		section.Raw = text
	}
	return section
}

// itemsPhases reads the phases and their step tables.
func (d *Document) itemsPhases(text string, section ItemSection) ItemSection {
	c, _ := contractOf("Phases and steps")
	blocks := markdown.Blocks(text)
	var phases []Item
	var hasTable []bool
	current := -1
	for _, block := range blocks {
		if block.Kind == markdown.KindHeading && block.Level == 3 {
			id, remark, goal, ok := parsePhaseHeading(block.Text)
			if !ok {
				section.Problem = fmt.Sprintf(`%s: section %q: heading %q, want "P-<number>: <goal>"`,
					section.File, section.Heading, block.Text)
				section.Raw = text
				return section
			}
			phases = append(phases, Item{
				ID: id, Remark: remark, Fields: map[string]string{"Goal": goal},
			})
			hasTable = append(hasTable, false)
			current = len(phases) - 1
			continue
		}
		if block.Kind == markdown.KindTable && current >= 0 && hasColumns(block.Columns, c.columns) {
			items, problem := parseItemTable(block, c, section.File, section.Heading)
			if problem != "" {
				section.Problem = problem
				section.Raw = text
				return section
			}
			phases[current].Items = append(phases[current].Items, items...)
			hasTable[current] = true
		}
	}
	if len(phases) == 0 {
		section.Problem = fmt.Sprintf(`%s: section %q: no heading, want "### P-<number>: <goal>"`,
			section.File, section.Heading)
		section.Raw = text
		return section
	}
	for i, phase := range phases {
		if !hasTable[i] {
			section.Problem = fmt.Sprintf(`%s: section %q: %s has no table with the columns %s`,
				section.File, section.Heading, phase.ID, strings.Join(c.columns, ", "))
			section.Raw = text
			return section
		}
	}
	section.Items = phases
	return section
}

// parsePhaseHeading returns the ID, remark and goal of a phase heading.
func parsePhaseHeading(text string) (id, remark, goal string, ok bool) {
	if !strings.HasPrefix(text, "P-") {
		return "", "", "", false
	}
	rest := text[2:]
	j := 0
	for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
		j++
	}
	if j == 0 {
		return "", "", "", false
	}
	id = "P-" + rest[:j]
	rest = rest[j:]
	if strings.HasPrefix(rest, " (v") {
		end := strings.Index(rest, "): ")
		if end < 0 {
			return "", "", "", false
		}
		inside := rest[2:end]
		if len(inside) < 2 || inside[0] != 'v' {
			return "", "", "", false
		}
		for k := 1; k < len(inside); k++ {
			if inside[k] < '0' || inside[k] > '9' {
				return "", "", "", false
			}
		}
		remark = inside
		goal = strings.TrimSpace(rest[end+3:])
	} else if strings.HasPrefix(rest, ": ") {
		goal = strings.TrimSpace(rest[2:])
	} else {
		return "", "", "", false
	}
	if goal == "" {
		return "", "", "", false
	}
	return id, remark, goal, true
}

// isNoneText reports whether a section has no text or a none marker.
func isNoneText(text string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(text))
	return trimmed == "" || trimmed == "none" || strings.HasPrefix(trimmed, "none.")
}

// hasColumns reports whether the header has every contract column.
func hasColumns(header, columns []string) bool {
	for _, column := range columns {
		if !slices.Contains(header, column) {
			return false
		}
	}
	return true
}

// parseItemTable reads the rows of one contract table.
func parseItemTable(block markdown.Block, c contract, file, heading string) ([]Item, string) {
	index := make(map[string]int, len(c.columns))
	for _, column := range c.columns {
		for i, header := range block.Columns {
			if header == column {
				index[column] = i
				break
			}
		}
	}
	var items []Item
	for _, row := range block.Rows {
		if allEmpty(row) {
			continue
		}
		if len(row) > 0 && strings.EqualFold(strings.TrimSpace(row[0]), "none") {
			continue
		}
		label := ""
		if len(row) > 0 {
			label = strings.TrimSpace(markdown.Plain(row[0]))
		}
		if len(row) != len(block.Columns) {
			return nil, fmt.Sprintf(`%s: section %q: row %q has %d cells, want %d`,
				file, heading, label, len(row), len(block.Columns))
		}
		item := Item{Fields: map[string]string{}}
		firstRaw := row[index[c.columns[0]]]
		item.ID, item.Remark = splitFirstCell(firstRaw)
		for _, column := range c.columns[1:] {
			item.Fields[column] = strings.TrimSpace(row[index[column]])
		}
		for _, column := range c.columns {
			allowed, ok := c.values[column]
			if !ok {
				continue
			}
			var raw string
			if column == c.columns[0] {
				raw = firstRaw
			} else {
				raw = item.Fields[column]
			}
			value, _ := splitValue(raw)
			if !slices.Contains(allowed, value) {
				return nil, fmt.Sprintf(`%s: section %q: row %q: column %q: unknown value %q, want %s`,
					file, heading, item.ID, column, value, joinOptions(allowed))
			}
		}
		items = append(items, item)
	}
	return items, ""
}

// allEmpty reports whether every cell is empty.
func allEmpty(cells []string) bool {
	for _, cell := range cells {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

// splitFirstCell returns the ID and the remark of a first cell.
func splitFirstCell(raw string) (id, remark string) {
	plain := strings.TrimSpace(markdown.Plain(raw))
	idx := strings.Index(plain, " (")
	if idx > 0 && strings.HasSuffix(plain, ")") {
		return strings.TrimSpace(plain[:idx]), strings.TrimSpace(plain[idx+2 : len(plain)-1])
	}
	return plain, ""
}

// splitValue returns the value and the remark of a cell.
func splitValue(raw string) (value, remark string) {
	plain := markdown.Plain(raw)
	idx := -1
	for _, sep := range []string{",", ":", " ("} {
		if at := strings.Index(plain, sep); at >= 0 && (idx < 0 || at < idx) {
			idx = at
		}
	}
	if idx < 0 {
		return strings.ToLower(strings.TrimSpace(plain)), ""
	}
	value = strings.ToLower(strings.TrimSpace(plain[:idx]))
	remark = strings.TrimSpace(plain[idx:])
	remark = strings.TrimSpace(strings.TrimLeft(remark, ",:"))
	remark = strings.Trim(remark, "()[]")
	return strings.TrimSpace(value), strings.TrimSpace(remark)
}
