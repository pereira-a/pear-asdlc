package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
)

const (
	agentMarker      = "  ┃ "
	statusMarker     = "  ● "
	statusContMarker = "    "
)

// recent keeps the last 10 activities for the live area and the failure output.
type recent struct {
	items []activity.Activity
}

// add adds an activity. A known ID replaces the earlier activity in place.
// A failed tool call moves to the end.
func (r *recent) add(a activity.Activity) {
	if a.ID != "" {
		for i := range r.items {
			if r.items[i].ID != a.ID {
				continue
			}
			if a.Kind == activity.KindTool && a.Failed {
				r.items = append(r.items[:i], r.items[i+1:]...)
				r.items = append(r.items, a)
			} else {
				r.items[i] = a
			}
			r.trim()
			return
		}
	}
	r.items = append(r.items, a)
	r.trim()
}

// trim keeps the last 10 activities.
func (r *recent) trim() {
	if len(r.items) > 10 {
		r.items = r.items[len(r.items)-10:]
	}
}

// rows returns the last lines of the activities, with at most limit lines.
// The limit is never more than 10.
func (r *recent) rows(width, limit int, p *Printer) []string {
	if limit <= 0 {
		return nil
	}
	limit = min(limit, 10)
	contentWidth := 0
	if width > 0 {
		contentWidth = max(width-len("  ┃ "), 1)
	}
	var lines []string
	for _, a := range r.items {
		lines = append(lines, activityRows(a, width, contentWidth, p)...)
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return lines
}

// activityRows returns the lines of one activity.
func activityRows(a activity.Activity, width, contentWidth int, p *Printer) []string {
	switch a.Kind {
	case activity.KindMessage:
		return markerRows(clean(a.Text), p.agentBase(), p.agentBase(), contentWidth)
	case activity.KindTool:
		parts := strings.Fields(a.Tool + " " + a.Target)
		text := strings.Join(parts, " ")
		if text == "" {
			return nil
		}
		limit := width
		if limit <= 0 {
			limit = 200
		}
		if a.Failed {
			truncated := ansi.Truncate(clean(failureMarker+"failed: "+text), limit, "")
			if rest, ok := strings.CutPrefix(truncated, failureMarker); ok {
				return []string{p.agentBase() + p.styled(p.styles.red, failureMarker) + rest}
			}
			return []string{p.agentBase() + truncated}
		}
		text = ansi.Truncate(clean(text), limit, "")
		return []string{p.agentBase() + text}
	case activity.KindRetry:
		text := fmt.Sprintf("retry %d of %d in %s", a.Attempt, a.MaxAttempts, a.Delay)
		if a.Text != "" {
			text += ": " + a.Text
		}
		return markerRows(clean(text), p.styled(p.styles.cyan, statusMarker), statusContMarker, contentWidth)
	case activity.KindCompaction:
		text := "compacts the context: " + a.Text
		return markerRows(clean(text), p.styled(p.styles.cyan, statusMarker), statusContMarker, contentWidth)
	default:
		return nil
	}
}

// markerRows wraps text and puts a marker before each non-empty line.
func markerRows(text, first, rest string, width int) []string {
	wrapped := wrapLines(text, width)
	var lines []string
	for line := range strings.SplitSeq(wrapped, "\n") {
		if line == "" {
			continue
		}
		marker := rest
		if len(lines) == 0 {
			marker = first
		}
		lines = append(lines, marker+line)
	}
	return lines
}
