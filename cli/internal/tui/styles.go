package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// styles holds the Lip Gloss styles of the TUI. Without color, no style has a
// color; bold and faint stay and the cursor row is inverted.
type styles struct {
	color bool

	pear            lipgloss.Style
	badge           lipgloss.Style
	badgeCyan       lipgloss.Style
	badgeRed        lipgloss.Style
	headingNeedsYou lipgloss.Style
	headingFailed   lipgloss.Style
	headingRunning  lipgloss.Style
	headingReady    lipgloss.Style
	headingDone     lipgloss.Style
	count           lipgloss.Style
	time            lipgloss.Style
	id              lipgloss.Style
	cursor          lipgloss.Style
	cursorRow       lipgloss.Style
	needRed         lipgloss.Style
	needYellow      lipgloss.Style
	needCyan        lipgloss.Style
	needFaint       lipgloss.Style
	symYellow       lipgloss.Style
	symRed          lipgloss.Style
	symCyan         lipgloss.Style
	symFaint        lipgloss.Style
	errorStyle      lipgloss.Style
	added           lipgloss.Style
	removed         lipgloss.Style
	sidebarFaint    lipgloss.Style
	filterText      lipgloss.Style
	filterPrompt    lipgloss.Style
	filterCursor    lipgloss.Style
	match           lipgloss.Style
	agent           lipgloss.Style
}

// newStyles returns the TUI styles with or without color.
func newStyles(color bool) styles {
	s := styles{
		color:           color,
		pear:            lipgloss.NewStyle().Bold(true),
		headingNeedsYou: lipgloss.NewStyle().Bold(true),
		headingFailed:   lipgloss.NewStyle().Bold(true),
		headingReady:    lipgloss.NewStyle().Bold(true),
		headingDone:     lipgloss.NewStyle().Bold(true).Faint(true),
		count:           lipgloss.NewStyle().Faint(true),
		time:            lipgloss.NewStyle().Faint(true),
		id:              lipgloss.NewStyle().Bold(true),
		needFaint:       lipgloss.NewStyle().Faint(true),
		symFaint:        lipgloss.NewStyle().Faint(true),
		sidebarFaint:    lipgloss.NewStyle().Faint(true),
	}
	if color {
		s.match = lipgloss.NewStyle().Foreground(lipgloss.Yellow).Bold(true)
		s.agent = lipgloss.NewStyle().Foreground(lipgloss.Magenta)
		s.pear = s.pear.Foreground(lipgloss.Black).Background(lipgloss.Yellow)
		s.badge = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
		s.badgeCyan = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
		s.badgeRed = lipgloss.NewStyle().Foreground(lipgloss.Red)
		s.headingNeedsYou = s.headingNeedsYou.Foreground(lipgloss.Yellow)
		s.headingFailed = s.headingFailed.Foreground(lipgloss.Red)
		s.cursor = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
		s.cursorRow = lipgloss.NewStyle().Background(lipgloss.BrightBlack)
		s.needRed = lipgloss.NewStyle().Foreground(lipgloss.Red)
		s.needYellow = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
		s.needCyan = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
		s.symYellow = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
		s.symRed = lipgloss.NewStyle().Foreground(lipgloss.Red)
		s.symCyan = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
		s.headingRunning = s.headingRunning.Foreground(lipgloss.Cyan)
		s.errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Red)
		s.added = lipgloss.NewStyle().Foreground(lipgloss.Green)
		s.removed = lipgloss.NewStyle().Foreground(lipgloss.Red)
	} else {
		s.cursorRow = lipgloss.NewStyle().Reverse(true)
		s.match = lipgloss.NewStyle().Reverse(true)
	}
	s.filterCursor = lipgloss.NewStyle().Reverse(true)
	return s
}

// selected adds the cursor row style to a base style.
func (s styles) selected(base lipgloss.Style, selected bool) lipgloss.Style {
	if !selected {
		return base
	}
	return base.Inherit(s.cursorRow)
}

// symbolFor returns the symbol and the style of a phase state.
func (s styles) symbolFor(state pipeline.State) (string, lipgloss.Style) {
	switch state {
	case pipeline.StateDone, pipeline.StateApproved:
		return "✓", lipgloss.NewStyle()
	case pipeline.StateNeedsReview, pipeline.StateBlocked:
		return "◆", s.symYellow
	case pipeline.StateFailed:
		return "✗", s.symRed
	case pipeline.StateRunning:
		return "●", s.symCyan
	case pipeline.StateOutOfDate, pipeline.StateInProgress:
		return "↻", s.symFaint
	case pipeline.StateNotStarted:
		return "○", s.symFaint
	case pipeline.StateSkipped:
		return "–", s.symFaint
	default:
		return "", lipgloss.NewStyle()
	}
}

// heading returns the style of a group heading.
func (s styles) heading(group string) lipgloss.Style {
	switch group {
	case "Needs you":
		return s.headingNeedsYou
	case "Failed":
		return s.headingFailed
	case "Running":
		return s.headingRunning
	case "Done":
		return s.headingDone
	default:
		return s.headingReady
	}
}
