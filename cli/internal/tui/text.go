package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// truncateCell cuts text to a number of cells and ends a cut text with an ellipsis.
func truncateCell(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(text) <= width {
		return text
	}
	return ansi.Truncate(text, width, "…")
}

// padCell cuts or pads text to exactly width cells.
func padCell(text string, width int) string {
	text = truncateCell(text, width)
	pad := width - ansi.StringWidth(text)
	if pad <= 0 {
		return text
	}
	return text + strings.Repeat(" ", pad)
}

// formatDuration returns a duration as 41s, 2m 41s or 1h 02m.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d/time.Minute), int(d/time.Second)%60)
	default:
		return fmt.Sprintf("%dh %02dm", int(d/time.Hour), int(d/time.Minute)%60)
	}
}

// formatAge returns the age of a time as now, 4m, 2h or 3d.
func formatAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	default:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	}
}

// cleanText removes escape sequences and control characters, and U+0080 to U+009F.
func cleanText(text string) string {
	text = ui.Clean(text)
	return strings.Map(func(r rune) rune {
		if r >= 0x80 && r <= 0x9f {
			return -1
		}
		return r
	}, text)
}

// scrollBarBounds returns the first and last row of a body that show the scroll bar.
func scrollBarBounds(rows, height, offset int) (int, int) {
	if height <= 0 || rows <= height {
		return 0, 0
	}
	length := min(max(height*height/rows, 1), height)
	maxOffset := max(rows-height, 1)
	start := min(max(offset*(height-length)/maxOffset, 0), height-length)
	return start, start + length
}
