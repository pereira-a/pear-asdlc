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

// Blocking returns the value of the Blocking column.
func (i Item) Blocking() string {
	value, _ := i.Value(ColumnBlocking)
	return value
}

// Severity returns the value of the Severity column.
func (i Item) Severity() string {
	value, _ := i.Value(ColumnSeverity)
	return value
}

// Status returns the value of the Status column.
func (i Item) Status() string {
	value, _ := i.Value(ColumnStatus)
	return value
}

// Verdict returns the value of the Verdict column.
func (i Item) Verdict() string {
	value, _ := i.Value(ColumnVerdict)
	return value
}

// Decided reports whether a decision is already made.
func (i Item) Decided() bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(i.Remark)), "decided") {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(i.Fields[ColumnProposal]), "Decided:")
}

// Resolved reports whether a question is resolved.
func (i Item) Resolved() bool {
	_, remark := i.Value(ColumnBlocking)
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(remark)), "resolved")
}

// ItemSection is the items of one contract section.
type ItemSection struct {
	File    string
	Heading string
	Items   []Item
	Problem error  // why pear cannot read the section, or nil
	Raw     string // original text of the section when Problem is not nil
}

// Items reads the contract items of a section.
func (d *Document) Items(heading string) ItemSection {
	file := d.file
	section := ItemSection{File: file, Heading: heading}
	if !d.exists {
		section.Problem = fmt.Errorf("%s does not exist", file)
		return section
	}
	text, err := d.Text(heading)
	if err != nil {
		section.Problem = err
		return section
	}
	if isNoneText(text) {
		return section
	}
	if heading == "Phases and steps" {
		return d.itemsPhases(text, section)
	}
	rule, ok := sectionRuleFor(d.phase, heading)
	if !ok {
		return section
	}
	blocks := markdown.Blocks(text)
	found := false
	for _, block := range blocks {
		if block.Kind != markdown.KindTable || !hasColumns(block.Columns, rule.columns) {
			continue
		}
		found = true
		items, itemProblem := parseItemTable(block, rule, file, heading)
		if itemProblem != nil {
			section.Problem = itemProblem
			section.Raw = text
			return section
		}
		section.Items = append(section.Items, items...)
	}
	if !found {
		section.Problem = fmt.Errorf(`%s: section %q: no table with the columns %s`,
			file, heading, strings.Join(rule.columns, ", "))
		section.Raw = text
	}
	return section
}

// itemsPhases reads the phases and their step tables.
func (d *Document) itemsPhases(text string, section ItemSection) ItemSection {
	rule, _ := sectionRuleFor(d.phase, "Phases and steps")
	blocks := markdown.Blocks(text)
	var phases []Item
	var hasTable []bool
	current := -1
	for _, block := range blocks {
		if block.Kind == markdown.KindHeading && block.Level == 3 {
			id, remark, goal, ok := parsePhaseHeading(block.Text)
			if !ok {
				section.Problem = fmt.Errorf(`%s: section %q: heading %q, want "P-<number>: <goal>"`,
					section.File, section.Heading, block.Text)
				section.Raw = text
				return section
			}
			phases = append(phases, Item{
				ID: id, Remark: remark, Fields: map[string]string{ColumnGoal: goal},
			})
			hasTable = append(hasTable, false)
			current = len(phases) - 1
			continue
		}
		if block.Kind == markdown.KindTable && current >= 0 && hasColumns(block.Columns, rule.columns) {
			items, problem := parseItemTable(block, rule, section.File, section.Heading)
			if problem != nil {
				section.Problem = problem
				section.Raw = text
				return section
			}
			phases[current].Items = append(phases[current].Items, items...)
			hasTable[current] = true
		}
	}
	if len(phases) == 0 {
		section.Problem = fmt.Errorf(`%s: section %q: no heading, want "### P-<number>: <goal>"`,
			section.File, section.Heading)
		section.Raw = text
		return section
	}
	for i, phase := range phases {
		if !hasTable[i] {
			section.Problem = fmt.Errorf(`%s: section %q: %s has no table with the columns %s`,
				section.File, section.Heading, phase.ID, strings.Join(rule.columns, ", "))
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
		var valid bool
		remark, goal, valid = parsePhaseVersion(rest)
		if !valid {
			return "", "", "", false
		}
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

// parsePhaseVersion returns the remark and goal of rest when it starts with a version.
func parsePhaseVersion(rest string) (remark, goal string, ok bool) {
	end := strings.Index(rest, "): ")
	if end < 0 {
		return "", "", false
	}
	inside := rest[2:end]
	if len(inside) < 2 || inside[0] != 'v' {
		return "", "", false
	}
	for k := 1; k < len(inside); k++ {
		if inside[k] < '0' || inside[k] > '9' {
			return "", "", false
		}
	}
	return inside, strings.TrimSpace(rest[end+3:]), true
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
func parseItemTable(block markdown.Block, c sectionRule, file, heading string) ([]Item, error) {
	index := columnIndex(block.Columns, c.columns)
	var items []Item
	for _, row := range block.Rows {
		if skipRow(row) {
			continue
		}
		item, err := parseItemRow(row, block.Columns, c, index, file, heading)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// columnIndex maps each contract column to its index in the table header.
func columnIndex(header, columns []string) map[string]int {
	index := make(map[string]int, len(columns))
	for _, column := range columns {
		for i, name := range header {
			if name == column {
				index[column] = i
				break
			}
		}
	}
	return index
}

// skipRow reports whether a table row is empty or a none marker.
func skipRow(row []string) bool {
	if allEmpty(row) {
		return true
	}
	return len(row) > 0 && strings.EqualFold(strings.TrimSpace(row[0]), "none")
}

// parseItemRow reads one row into an item and checks its values.
func parseItemRow(row, header []string, c sectionRule, index map[string]int, file, heading string) (Item, error) {
	label := ""
	if len(row) > 0 {
		label = strings.TrimSpace(markdown.Plain(row[0]))
	}
	if len(row) != len(header) {
		return Item{}, fmt.Errorf(`%s: section %q: row %q has %d cells, want %d`,
			file, heading, label, len(row), len(header))
	}
	item := Item{Fields: map[string]string{}}
	firstRaw := row[index[c.columns[0]]]
	item.ID, item.Remark = splitFirstCell(firstRaw)
	for _, column := range c.columns[1:] {
		item.Fields[column] = strings.TrimSpace(row[index[column]])
	}
	if err := checkItemValues(item, firstRaw, c, file, heading); err != nil {
		return Item{}, err
	}
	return item, nil
}

// checkItemValues checks the allowed values of one item.
func checkItemValues(item Item, firstRaw string, c sectionRule, file, heading string) error {
	for _, column := range c.columns {
		allowed, ok := c.values[column]
		if !ok {
			continue
		}
		raw := item.Fields[column]
		if column == c.columns[0] {
			raw = firstRaw
		}
		value, _ := splitValue(raw)
		if !slices.Contains(allowed, value) {
			return fmt.Errorf(`%s: section %q: row %q: column %q: unknown value %q, want %s`,
				file, heading, item.ID, column, value, joinOptions(allowed))
		}
	}
	return nil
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
