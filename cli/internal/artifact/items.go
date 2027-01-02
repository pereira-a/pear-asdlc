package artifact

import (
	"errors"
	"fmt"
	"regexp"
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

// open reports whether a question still needs an answer.
func (i Item) open() bool { return !i.Resolved() }

// blocks reports whether an open question blocks the phase.
func (i Item) blocks() bool { return i.open() && i.Blocking() == BlockingYes }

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
	section := ItemSection{File: d.file, Heading: heading}
	text, err := d.Text(heading)
	if err != nil {
		section.Problem = err
		return section
	}
	rule, ok := sectionRuleFor(d.phase, heading)
	if !ok || isNoneText(text) {
		return section
	}
	read := tableItems
	if heading == "Phases and steps" {
		read = phaseItems
	}
	section.Items, err = read(markdown.Blocks(text), rule)
	if err != nil {
		section.Problem = fmt.Errorf("%s: section %q: %w", d.file, heading, err)
		section.Raw = text
	}
	return section
}

// tableItems reads the rows of the contract tables of a section.
func tableItems(blocks []markdown.Block, rule sectionRule) ([]Item, error) {
	var items []Item
	found := false
	for _, block := range blocks {
		if block.Kind != markdown.KindTable || !hasColumns(block.Columns, rule.columns) {
			continue
		}
		found = true
		rows, err := parseItemTable(block, rule)
		if err != nil {
			return nil, err
		}
		items = append(items, rows...)
	}
	if !found {
		return nil, fmt.Errorf("no table with the columns %s", strings.Join(rule.columns, ", "))
	}
	return items, nil
}

// phaseItems reads the phases and their step tables.
func phaseItems(blocks []markdown.Block, rule sectionRule) ([]Item, error) {
	var phases []Item
	var hasTable []bool
	for _, block := range blocks {
		last := len(phases) - 1
		switch {
		case block.Kind == markdown.KindHeading && block.Level == 3:
			id, remark, goal, ok := parsePhaseHeading(block.Text)
			if !ok {
				return nil, fmt.Errorf(`heading %q, want "P-<number>: <goal>"`, block.Text)
			}
			phases = append(phases, Item{ID: id, Remark: remark, Fields: map[string]string{ColumnGoal: goal}})
			hasTable = append(hasTable, false)
		case block.Kind == markdown.KindTable && last >= 0 && hasColumns(block.Columns, rule.columns):
			steps, err := parseItemTable(block, rule)
			if err != nil {
				return nil, err
			}
			phases[last].Items = append(phases[last].Items, steps...)
			hasTable[last] = true
		}
	}
	if len(phases) == 0 {
		return nil, errors.New(`no heading, want "### P-<number>: <goal>"`)
	}
	if i := slices.Index(hasTable, false); i >= 0 {
		return nil, fmt.Errorf("%s has no table with the columns %s", phases[i].ID, strings.Join(rule.columns, ", "))
	}
	return phases, nil
}

// phaseHeading is "P-<number>: <goal>" or "P-<number> (v<n>): <goal>".
var phaseHeading = regexp.MustCompile(`^(P-[0-9]+)(?: \((v[0-9]+)\))?: (.+)$`)

// parsePhaseHeading returns the ID, remark and goal of a phase heading.
func parsePhaseHeading(text string) (id, remark, goal string, ok bool) {
	m := phaseHeading.FindStringSubmatch(text)
	if m == nil || strings.TrimSpace(m[3]) == "" {
		return "", "", "", false
	}
	return m[1], m[2], strings.TrimSpace(m[3]), true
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
func parseItemTable(block markdown.Block, c sectionRule) ([]Item, error) {
	index := columnIndex(block.Columns, c.columns)
	var items []Item
	for _, row := range block.Rows {
		if SkipRow(row) {
			continue
		}
		item, err := parseItemRow(row, block.Columns, c, index)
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
		index[column] = slices.Index(header, column)
	}
	return index
}

// SkipRow reports whether a table row is empty or a none marker.
func SkipRow(row []string) bool {
	if strings.TrimSpace(strings.Join(row, "")) == "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(row[0]), "none")
}

// parseItemRow reads one row into an item and checks its values.
func parseItemRow(row, header []string, c sectionRule, index map[string]int) (Item, error) {
	label := ""
	if len(row) > 0 {
		label = strings.TrimSpace(markdown.Plain(row[0]))
	}
	if len(row) != len(header) {
		return Item{}, fmt.Errorf(`row %q has %d cells, want %d`,
			label, len(row), len(header))
	}
	item := Item{Fields: map[string]string{}}
	firstRaw := row[index[c.columns[0]]]
	item.ID, item.Remark = SplitFirstCell(firstRaw)
	for _, column := range c.columns[1:] {
		item.Fields[column] = strings.TrimSpace(row[index[column]])
	}
	if err := checkItemValues(item, firstRaw, c); err != nil {
		return Item{}, err
	}
	return item, nil
}

// checkItemValues checks the allowed values of one item.
func checkItemValues(item Item, firstRaw string, c sectionRule) error {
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
			return fmt.Errorf(`row %q: column %q: unknown value %q, want %s`,
				item.ID, column, value, joinOptions(allowed))
		}
	}
	return nil
}

// SplitFirstCell returns the ID and the remark of a first cell.
func SplitFirstCell(raw string) (id, remark string) {
	plain := strings.TrimSpace(markdown.Plain(raw))
	id, rest, _ := strings.Cut(plain, " (")
	if remark, ok := strings.CutSuffix(rest, ")"); ok && id != "" {
		return strings.TrimSpace(id), strings.TrimSpace(remark)
	}
	return plain, ""
}

// remarkStart is the text between a value and its remark.
var remarkStart = regexp.MustCompile(`[,:]| \(`)

// splitValue returns the value and the remark of a cell.
func splitValue(raw string) (value, remark string) {
	plain := markdown.Plain(raw)
	if at := remarkStart.FindStringIndex(plain); at != nil {
		remark = strings.TrimLeft(strings.TrimSpace(plain[at[0]:]), ",:")
		remark = strings.TrimSpace(strings.Trim(strings.TrimSpace(remark), "()[]"))
		plain = plain[:at[0]]
	}
	return strings.ToLower(strings.TrimSpace(plain)), remark
}
