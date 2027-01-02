package outline

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// itemID is the format of an item ID.
var itemID = regexp.MustCompile(`^[A-Z]+-[0-9]+$`)

// headingItemPattern is a level 3 heading with an ID and an optional remark.
var headingItemPattern = regexp.MustCompile(`^([A-Z]+-[0-9]+)(?: \(([^)]*)\))?: (.+)$`)

// refPattern is an item ID named in the text of an item.
var refPattern = regexp.MustCompile(`\b[A-Z]+-[0-9]+\b`)

// parseSectionBody splits the text of a section into text and items.
func parseSectionBody(body string) (string, []Item, error) {
	var texts []string
	var items []Item
	for _, part := range markdown.Sections(body, 3) {
		if part.Level == 3 {
			item, err := headingItem(part)
			if err != nil {
				return "", nil, err
			}
			items = append(items, item)
			continue
		}
		text, tableItems, err := parseTables(part.Text)
		if err != nil {
			return "", nil, err
		}
		if text != "" {
			texts = append(texts, text)
		}
		items = append(items, tableItems...)
	}
	return strings.Join(texts, "\n\n"), items, nil
}

// headingItem builds the item of a level 3 heading.
func headingItem(part markdown.Section) (Item, error) {
	id, remark, title := parseHeading(part.Heading)
	item := Item{
		ID: id, Remark: remark, Title: title,
		Key: artifact.Field{Value: part.Heading},
	}
	text, items, err := parseTables(part.Text)
	if err != nil {
		return Item{}, err
	}
	item.Text = text
	item.Items = items
	item.Refs = itemRefs(item)
	return item, nil
}

// parseHeading returns the ID, remark and title of a level 3 heading.
func parseHeading(text string) (id, remark, title string) {
	text = strings.TrimSpace(text)
	if m := headingItemPattern.FindStringSubmatch(text); m != nil {
		if goal := strings.TrimSpace(m[3]); goal != "" {
			return m[1], strings.TrimSpace(m[2]), goal
		}
	}
	return "", "", text
}

// parseTables returns the text between tables and the items of the tables.
func parseTables(text string) (string, []Item, error) {
	rest, tables := markdown.SplitTables(text)
	var items []Item
	for _, table := range tables {
		for _, cells := range table.Rows {
			if len(cells) != len(table.Columns) {
				label := ""
				if len(cells) > 0 {
					label = strings.TrimSpace(markdown.Plain(cells[0]))
				}
				return "", nil, fmt.Errorf(`row %q has %d cells, want %d`,
					label, len(cells), len(table.Columns))
			}
			items = append(items, tableItem(table.Columns, cells))
		}
	}
	return rest, items, nil
}

// tableItem builds the item of one table row.
func tableItem(columns, cells []string) Item {
	id, remark := artifact.SplitFirstCell(cells[0])
	if !itemID.MatchString(id) {
		id, remark = "", ""
	}
	fields := make([]artifact.Field, 0, len(columns)-1)
	for i := 1; i < len(columns); i++ {
		fields = append(fields, artifact.Field{Name: columns[i], Value: cells[i]})
	}
	item := Item{
		ID: id, Remark: remark,
		Key:    artifact.Field{Name: columns[0], Value: cells[0]},
		Fields: fields,
		None:   artifact.SkipRow(cells),
	}
	item.Title = tableItemTitle(item, "")
	item.Refs = itemRefs(item)
	return item
}

// tableItemTitle returns the title of a table item for a title column.
func tableItemTitle(item Item, titleColumn string) string {
	if item.ID == "" {
		return item.Key.Value
	}
	if titleColumn != "" {
		if item.Key.Name == titleColumn {
			return item.Key.Value
		}
		for _, field := range item.Fields {
			if field.Name == titleColumn {
				return field.Value
			}
		}
	}
	if len(item.Fields) > 0 {
		return item.Fields[0].Value
	}
	return ""
}

// retitleItem sets the title and side remark of every table item for the title
// and side columns.
func retitleItem(item *Item, titleColumn, sideColumn string) {
	if item.Key.Name != "" {
		item.Title = tableItemTitle(*item, titleColumn)
		item.Side = itemColumnValue(*item, sideColumn)
	}
	for i := range item.Items {
		retitleItem(&item.Items[i], titleColumn, sideColumn)
	}
}

// itemColumnValue returns the value of a column of a table item.
func itemColumnValue(item Item, column string) string {
	if column == "" {
		return ""
	}
	if item.Key.Name == column {
		return item.Key.Value
	}
	for _, field := range item.Fields {
		if field.Name == column {
			return field.Value
		}
	}
	return ""
}

// Refs returns the distinct item IDs that text names, in the order of the text.
func Refs(text string) []string {
	seen := map[string]bool{}
	var refs []string
	for _, match := range refPattern.FindAllString(text, -1) {
		if seen[match] {
			continue
		}
		seen[match] = true
		refs = append(refs, match)
	}
	return refs
}

// itemRefs returns the distinct IDs that the cells, title and text of an item
// name, without its own ID.
func itemRefs(item Item) []string {
	parts := []string{item.Key.Value}
	for _, field := range item.Fields {
		parts = append(parts, field.Value)
	}
	parts = append(parts, item.Title, item.Text)
	seen := map[string]bool{}
	if item.ID != "" {
		seen[item.ID] = true
	}
	var refs []string
	for _, part := range parts {
		for _, match := range Refs(part) {
			if seen[match] {
				continue
			}
			seen[match] = true
			refs = append(refs, match)
		}
	}
	return refs
}
