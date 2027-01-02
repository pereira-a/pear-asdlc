package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// planPhasesTitle is the outline title of the section whose items are the
// phases of a plan, each with its steps.
const planPhasesTitle = "Plan phases"

// cannotReadRemark is the side remark of a section with a problem.
const cannotReadRemark = "cannot read"

// phasePart is one labelled value or one block of text of a node.
type phasePart struct {
	Label string
	Text  string
}

// phaseNode is one row of the phase tree.
type phaseNode struct {
	key        string
	id         string
	title      string
	side       string
	count      string
	needs      bool
	parts      []phasePart
	children   []*phaseNode
	refs       []string
	startsOpen bool
	problem    string
	raw        string
	heading    string
	firstCell  string
	section    bool
	noChange   bool
	parent     *phaseNode
}

// phaseTree is the data that the phase screen renders.
type phaseTree struct {
	page     app.PhasePage
	topTexts []string
	topNodes []*phaseNode
	summary  string
	sections []*phaseNode
	headings []string
}

// buildPhaseTree turns one phase page into a tree of rows. It has no width and
// no colors.
func buildPhaseTree(page app.PhasePage, gate pipeline.GateKind) *phaseTree {
	tree := &phaseTree{page: page}
	state := displayState(gate, page.Phase, page.Symbol)
	needsState := state == pipeline.StateBlocked ||
		state == pipeline.StateNeedsReview || state == pipeline.StateFailed
	seen := map[string]int{}
	var summaryNode *phaseNode
	hasSummary := false
	for i := range page.Outline.Top {
		section := &page.Outline.Top[i]
		if isSummarySection(section) {
			hasSummary = true
			tree.addSummary(section, needsState, seen, &summaryNode)
			continue
		}
		tree.addTopSection(section, needsState, seen)
	}
	tree.sections = append(tree.sections, tree.topNodes...)
	tree.addOutlineSections(page, needsState, seen)
	if summaryNode != nil {
		tree.sections = append(tree.sections, summaryNode)
	} else if hasSummary {
		tree.headings = appendUnique(tree.headings, summaryHeading)
	}
	if elseNode := everythingElseNode(page.Outline, tree.headings, seen); elseNode != nil {
		tree.sections = append(tree.sections, elseNode)
	}
	return tree
}

// summaryHeading is the heading of the summary section.
const summaryHeading = "Summary"

// isSummarySection reports whether a Top section is the summary.
func isSummarySection(section *outline.Section) bool {
	return section.Heading == summaryHeading || section.Title == summaryHeading
}

// addSummary adds the text and items of a summary section to the tree.
func (tree *phaseTree) addSummary(section *outline.Section, needsState bool, seen map[string]int, summaryNode **phaseNode) {
	if text := strings.TrimSpace(section.Text); text != "" {
		tree.summary = joinTexts(tree.summary, text)
	}
	if section.Problem == nil && len(visibleItems(section.Items)) == 0 {
		return
	}
	copy := *section
	copy.Heading, copy.Title, copy.Text = summaryHeading, summaryHeading, ""
	node := sectionNode(&copy, needsState, seen)
	if *summaryNode == nil {
		*summaryNode = node
		return
	}
	(*summaryNode).children = append((*summaryNode).children, node.children...)
	if node.problem != "" {
		(*summaryNode).problem, (*summaryNode).raw = node.problem, node.raw
	}
}

// addTopSection adds the heading, text and rows of a non-summary Top section.
func (tree *phaseTree) addTopSection(section *outline.Section, needsState bool, seen map[string]int) {
	if section.Heading != "" {
		tree.headings = appendUnique(tree.headings, section.Heading)
	}
	if text := strings.TrimSpace(section.Text); text != "" {
		tree.topTexts = append(tree.topTexts, text)
	}
	if section.Problem == nil && len(visibleItems(section.Items)) == 0 {
		return
	}
	copy := *section
	copy.Text = ""
	if node := sectionNode(&copy, needsState, seen); node != nil {
		tree.topNodes = append(tree.topNodes, node)
	}
}

// addOutlineSections adds the outline sections and their headings.
func (tree *phaseTree) addOutlineSections(page app.PhasePage, needsState bool, seen map[string]int) {
	for i := range page.Outline.Sections {
		section := &page.Outline.Sections[i]
		if section.Heading != "" && (section.Empty || section.Heading != section.Title) {
			tree.headings = appendUnique(tree.headings, section.Heading)
		}
		if section.Empty {
			continue
		}
		if node := sectionNode(section, needsState, seen); node != nil {
			tree.sections = append(tree.sections, node)
		}
	}
}

// appendUnique appends text when it is not in values.
func appendUnique(values []string, text string) []string {
	if text == "" || slices.Contains(values, text) {
		return values
	}
	return append(values, text)
}

// joinTexts joins two texts with an empty line.
func joinTexts(a, b string) string {
	if a == "" {
		return b
	}
	return a + "\n\n" + b
}

// sectionNode builds the node of one outline section.
func sectionNode(section *outline.Section, needsState bool, seen map[string]int) *phaseNode {
	key := uniqueKey(seen, "section", section.Heading, section.Title)
	node := &phaseNode{
		key:        key,
		title:      section.Title,
		heading:    section.Heading,
		needs:      section.NeedsMe && needsState,
		startsOpen: section.StartsOpen,
		section:    true,
	}
	if node.title == "" {
		node.title = section.Heading
	}
	if section.Problem != nil {
		node.problem = section.Problem.Error()
		node.raw = section.Raw
		node.side = cannotReadRemark
		node.refs = outline.Refs(section.Text + "\n" + section.Raw)
	} else if text := strings.TrimSpace(section.Text); text != "" {
		node.parts = append(node.parts, phasePart{Text: text})
		node.refs = outline.Refs(section.Text)
	}
	if node.title == "Description" && section.Heading == "Description" {
		node.side = "as the reviewer sees it"
	}
	node.count = sectionCount(section)
	for i := range section.Items {
		item := &section.Items[i]
		if item.None {
			continue
		}
		child := itemNode(item, section.Heading, key, seen)
		if child != nil {
			if section.Title == "Checks that did not pass" && child.id == "" {
				failedCheckNode(child, item)
			}
			if section.Title == planPhasesTitle {
				child.count = stepCount(len(planSteps(item)))
			}
			child.parent = node
			node.children = append(node.children, child)
		}
	}
	return node
}

// uniqueKey returns a key that was not used before.
func uniqueKey(seen map[string]int, kind string, parts ...string) string {
	base := kind + ":" + strings.Join(parts, "|")
	seen[base]++
	if seen[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s#%d", base, seen[base])
}

// itemNode builds the node of one outline item and its children.
func itemNode(item *outline.Item, heading, parentKey string, seen map[string]int) *phaseNode {
	if item.None {
		return nil
	}
	path := item.ID
	if path == "" {
		path = item.Title
	}
	key := itemKey(seen, heading, parentKey, path, item.ID == "")
	node := &phaseNode{
		key:       key,
		id:        item.ID,
		title:     item.Title,
		side:      itemSide(item),
		refs:      item.Refs,
		firstCell: strings.TrimSpace(markdown.Plain(item.Key.Value)),
	}
	if len(item.Fields) > 0 || strings.TrimSpace(item.Text) != "" {
		node.parts = itemParts(item)
	}
	for i := range item.Items {
		childItem := &item.Items[i]
		if childItem.None {
			continue
		}
		childNode := itemNode(childItem, heading, key, seen)
		if childNode != nil {
			childNode.parent = node
			node.children = append(node.children, childNode)
		}
	}
	return node
}

// itemKey returns the stable key of an item: the file section heading and the
// ID path, never the outline title.
func itemKey(seen map[string]int, heading, parentKey, path string, noID bool) string {
	if strings.HasPrefix(parentKey, "section:") {
		parentKey = ""
	}
	if parentKey != "" {
		parentKey = strings.TrimPrefix(parentKey, "item:")
	}
	if noID {
		path = "text:" + path
	}
	base := "item:" + heading
	if parentKey != "" {
		base += "|" + strings.TrimPrefix(parentKey, heading+"|")
	}
	if path != "" {
		base += "|" + path
	}
	seen[base]++
	if seen[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s#%d", base, seen[base])
}

// failedCheckNode shows a failed check without an ID as its check name and
// command, with the result as the side remark.
func failedCheckNode(node *phaseNode, item *outline.Item) {
	command := itemField(item, artifact.ColumnCommand)
	if strings.TrimSpace(command) == "" {
		return
	}
	check := strings.TrimSpace(markdown.Plain(item.Key.Value))
	node.id = check
	node.title = strings.TrimSpace(command)
	if result := itemField(item, artifact.ColumnResult); strings.TrimSpace(result) != "" {
		node.side = strings.TrimSpace(result)
	}
}

// itemField returns the value of a named field of an item.
func itemField(item *outline.Item, name string) string {
	for _, field := range item.Fields {
		if field.Name == name {
			return field.Value
		}
	}
	return ""
}

// itemSide returns the side remark of an item. A value equal to the title is
// left out.
func itemSide(item *outline.Item) string {
	title := strings.TrimSpace(markdown.Plain(item.Title))
	var parts []string
	if value := strings.TrimSpace(item.Remark); value != "" && value != title {
		parts = append(parts, value)
	}
	if value := strings.TrimSpace(item.Side); value != "" && value != title &&
		!slices.ContainsFunc(parts, func(v string) bool { return strings.EqualFold(v, value) }) {
		parts = append(parts, value)
	}
	return strings.Join(parts, ", ")
}

// itemParts returns the fields and text of an open item. The field that holds
// the title stays out of the parts.
func itemParts(item *outline.Item) []phasePart {
	var parts []phasePart
	skippedTitle := item.ID == ""
	for _, field := range item.Fields {
		if !skippedTitle && field.Value == item.Title {
			skippedTitle = true
			continue
		}
		if strings.TrimSpace(field.Value) == "" {
			continue
		}
		parts = append(parts, phasePart{Label: field.Name, Text: field.Value})
	}
	if text := strings.TrimSpace(item.Text); text != "" {
		parts = append(parts, phasePart{Text: text})
	}
	return parts
}

// sectionCount returns the count text of a section. It counts only the real
// items of the section; a section without such items has no count.
func sectionCount(section *outline.Section) string {
	if section.Title == planPhasesTitle {
		steps := 0
		for _, item := range visibleItems(section.Items) {
			steps += len(planSteps(item))
		}
		return stepCount(steps)
	}
	items := realItems(section)
	if len(items) == 0 {
		return ""
	}
	switch section.Title {
	case "Step log":
		return stepLogCount(items)
	case "Gate, run again":
		return gateCount(items)
	case "Other criteria":
		return otherCriteriaCount(items)
	}
	return strconv.Itoa(len(items))
}

// realItems returns the items that a section counts. In a known section these
// are the rows with its column and the headings with an ID, not other blocks
// below it. In a section that the templates do not have, all items must be rows
// of one kind of table or headings with an ID, else there are none.
func realItems(section *outline.Section) []*outline.Item {
	if section.Prose {
		return nil
	}
	items := visibleItems(section.Items)
	isHeading := func(item *outline.Item) bool { return item.Key.Name == "" && item.ID != "" }
	if section.Column != "" {
		return slices.DeleteFunc(items, func(item *outline.Item) bool {
			return !isHeading(item) && !hasColumn(item, section.Column)
		})
	}
	if len(items) == 0 || slices.ContainsFunc(items, func(item *outline.Item) bool {
		return !isHeading(item) && (item.Key.Name == "" || item.Key.Name != items[0].Key.Name)
	}) {
		return nil
	}
	return items
}

// hasColumn reports whether a table item has the named column.
func hasColumn(item *outline.Item, column string) bool {
	return item.Key.Name == column ||
		slices.ContainsFunc(item.Fields, func(f artifact.Field) bool { return f.Name == column })
}

// planSteps returns the step rows of a plan phase.
func planSteps(phase *outline.Item) []*outline.Item {
	return slices.DeleteFunc(visibleItems(phase.Items), func(item *outline.Item) bool {
		return item.Key.Name != "Step"
	})
}

// stepCount returns the count of steps, or nothing when there are none.
func stepCount(n int) string {
	if n == 0 {
		return ""
	}
	return countNoun(n, "step")
}

// visibleItems returns the items that are not None.
func visibleItems(items []outline.Item) []*outline.Item {
	var out []*outline.Item
	for i := range items {
		if !items[i].None {
			out = append(out, &items[i])
		}
	}
	return out
}

// stepLogCount returns the done-of-total count of Step log.
func stepLogCount(items []*outline.Item) string {
	if len(items) == 0 {
		return ""
	}
	done := 0
	for _, item := range items {
		if strings.EqualFold(fieldPlain(*item, artifact.ColumnStatus), "done") {
			done++
		}
	}
	return fmt.Sprintf("%d of %d", done, len(items))
}

// gateCount returns the pass-of-total count of the verify gate.
func gateCount(items []*outline.Item) string {
	if len(items) == 0 {
		return ""
	}
	passed := 0
	for _, item := range items {
		if fieldPlain(*item, artifact.ColumnExitCode) == "0" {
			passed++
		}
	}
	return fmt.Sprintf("%d of %d pass", passed, len(items))
}

// otherCriteriaCount returns the met-of-total count of Other criteria.
func otherCriteriaCount(items []*outline.Item) string {
	total, met := 0, 0
	for _, item := range items {
		verdict := fieldPlain(*item, artifact.ColumnVerdict)
		if verdict == artifact.CriterionGone {
			continue
		}
		total++
		if verdict == artifact.CriterionMet {
			met++
		}
	}
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d met", met, total)
}

// fieldPlain returns the plain text of a field of an item.
func fieldPlain(item outline.Item, column string) string {
	if item.Key.Name == column {
		return strings.ToLower(strings.TrimSpace(markdown.Plain(item.Key.Value)))
	}
	for _, field := range item.Fields {
		if field.Name == column {
			return strings.ToLower(strings.TrimSpace(markdown.Plain(field.Value)))
		}
	}
	return ""
}

// everythingElseNode returns the last section of a phase page.
func everythingElseNode(out outline.Outline, headings []string, seen map[string]int) *phaseNode {
	var fields []phasePart
	var refs []string
	for _, field := range append(append([]artifact.Field{}, out.Fields...), out.Else.Fields...) {
		value := strings.TrimSpace(field.Value)
		if value == "" {
			continue
		}
		fields = append(fields, phasePart{Label: field.Name, Text: field.Value})
		refs = append(refs, outline.Refs(field.Value)...)
	}
	var children []*phaseNode
	if len(fields) > 0 {
		children = append(children, &phaseNode{
			key: "else|fields", title: "Fields", parts: fields,
			refs: distinctStrings(refs), noChange: true,
		})
	}
	for _, heading := range headings {
		children = append(children, &phaseNode{
			key: uniqueKey(seen, "elseheading", heading), title: heading,
			refs: outline.Refs(heading),
		})
	}
	for i := range out.Else.Sections {
		section := &out.Else.Sections[i]
		if section.Empty {
			continue
		}
		node := sectionNode(section, false, seen)
		if node != nil {
			markNoChange(node)
			children = append(children, node)
		}
	}
	if len(children) == 0 {
		return nil
	}
	node := &phaseNode{
		key:      "else",
		title:    "Everything else in " + out.Phase.File(),
		children: children,
		section:  true,
	}
	for _, child := range children {
		child.parent = node
	}
	return node
}

// markNoChange marks a subtree as text that changes in every version.
func markNoChange(node *phaseNode) {
	node.noChange = true
	for _, child := range node.children {
		markNoChange(child)
	}
}

// distinctStrings returns the unique texts in their order.
func distinctStrings(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
