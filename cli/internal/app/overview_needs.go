package app

import (
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// needAccumulator builds the What needs you list one group at a time.
type needAccumulator struct {
	phase          artifact.Phase
	needs          []NeedItem
	title          string
	total          int
	more           int
	shown          int
	hasProblem     bool
	hasItemGroup   bool
	allFromCommits bool
	noun           string
	mixedNoun      bool
}

// buildNeeds turns the Needs groups of a gate view into the overview list.
func buildNeeds(view gateview.View, phase artifact.Phase) (needs []NeedItem, title string, total, more int, totalText string) {
	acc := needAccumulator{phase: phase, title: "What needs you", allFromCommits: true}
	for _, group := range view.Needs {
		acc.addGroup(group)
	}
	acc.finish()
	return acc.needs, acc.title, acc.total, acc.more, acc.totalText()
}

// addGroup adds the items of one group to the list.
func (a *needAccumulator) addGroup(group gateview.Group) {
	if group.Title == "Verdict" {
		return
	}
	if group.Problem != "" {
		a.hasProblem = true
		a.needs = append(a.needs, NeedItem{
			ID: group.Title, Text: oneLineText(group.Problem), Problem: true,
			Phase: a.phase, Lookup: group.Title,
		})
		return
	}
	items := groupNeedItems(group)
	if len(items) == 0 {
		return
	}
	if !a.hasItemGroup {
		a.hasItemGroup = true
		a.noun = group.Noun
	}
	if group.Title != "Commits that are not verified" {
		a.allFromCommits = false
	}
	if group.Noun != a.noun {
		a.mixedNoun = true
	}
	for _, item := range items {
		a.total++
		item.Phase = a.phase
		if item.Lookup == "" {
			item.Lookup = entryLookup(item.ID)
		}
		if a.shown < 5 {
			a.needs = append(a.needs, item)
			a.shown++
			continue
		}
		a.more++
	}
}

// finish sets the title of the list.
func (a *needAccumulator) finish() {
	if a.hasItemGroup && !a.hasProblem && a.allFromCommits {
		a.title = "Commits that are not verified"
		return
	}
	a.title = "What needs you"
}

// totalText returns the total phrase for the state line.
func (a *needAccumulator) totalText() string {
	if a.total == 0 || a.hasProblem {
		return ""
	}
	name := a.noun
	if a.mixedNoun || name == "" {
		name = "item"
	}
	return countPhrase(a.total, name)
}

// groupNeedItems returns the items of one group as one-line texts.
func groupNeedItems(group gateview.Group) []NeedItem {
	text := func(s string) string {
		if group.Agent {
			s = markdown.Plain(s)
		}
		return oneLineText(s)
	}
	if len(group.Entries) > 0 {
		items := make([]NeedItem, 0, len(group.Entries))
		for _, entry := range group.Entries {
			items = append(items, NeedItem{
				ID: entry.ID, Text: text(entry.Text), Lookup: entryLookup(entry.ID),
			})
		}
		return items
	}
	if strings.TrimSpace(group.Text) == "" {
		return nil
	}
	return []NeedItem{{ID: group.Title, Text: text(group.Text), Lookup: group.Title}}
}

// entryLookup returns the ID of a gate entry without its remark.
func entryLookup(id string) string {
	if before, _, ok := strings.Cut(id, " ("); ok && strings.TrimSpace(before) != "" {
		return strings.TrimSpace(before)
	}
	return strings.TrimSpace(id)
}

// oneLineText puts text on one line with single spaces.
func oneLineText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
