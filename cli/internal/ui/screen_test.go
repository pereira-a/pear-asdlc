package ui

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// screen is a test terminal with a width and a height. It applies LF, CR,
// cursor up, erase below, color codes and automatic wrap. It fails the test on
// any other sequence.
type screen struct {
	t      *testing.T
	width  int
	height int

	mu    sync.Mutex
	rows  [][]string
	row   int
	col   int
	buf   []byte
	raw   strings.Builder
	wraps int
}

func newScreen(t *testing.T, width, height int) *screen {
	t.Helper()
	return &screen{t: t, width: width, height: height}
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.raw.Write(p)
	s.buf = append(s.buf, p...)
	for len(s.buf) > 0 {
		switch {
		case s.buf[0] == '\x1b':
			n, complete := s.escape(s.buf)
			if !complete {
				return len(p), nil
			}
			s.buf = s.buf[n:]
		case s.buf[0] == '\n':
			s.row++
			s.col = 0
			s.buf = s.buf[1:]
		case s.buf[0] == '\r':
			s.col = 0
			s.buf = s.buf[1:]
		case s.buf[0] < 0x20 || s.buf[0] == 0x7f:
			s.t.Errorf("screen: unexpected control character %q", s.buf[0])
			s.buf = s.buf[1:]
		default:
			if !utf8.FullRune(s.buf) {
				return len(p), nil
			}
			r, size := utf8.DecodeRune(s.buf)
			if r == utf8.RuneError && size == 1 {
				s.t.Errorf("screen: invalid UTF-8")
				s.buf = s.buf[1:]
				continue
			}
			s.put(r)
			s.buf = s.buf[size:]
		}
	}
	return len(p), nil
}

func (s *screen) escape(data []byte) (int, bool) {
	if len(data) < 2 {
		return 0, false
	}
	if data[1] != '[' {
		s.t.Errorf("screen: unexpected escape sequence %q", string(data[:2]))
		return 2, true
	}
	i := 2
	for i < len(data) && data[i] >= 0x20 && data[i] <= 0x3f {
		i++
	}
	if i >= len(data) {
		return 0, false
	}
	final := data[i]
	if final < 0x40 || final > 0x7e {
		s.t.Errorf("screen: malformed escape sequence %q", string(data[:i+1]))
		return i + 1, true
	}
	s.applyEscape(final, string(data[2:i]), string(data[:i+1]))
	return i + 1, true
}

// applyEscape applies one complete escape sequence with its parameters.
func (s *screen) applyEscape(final byte, params, seq string) {
	switch final {
	case 'm':
		s.styleSequence(params, seq)
	case 'A':
		s.cursorUp(params, seq)
	case 'J':
		s.eraseSequence(params, seq)
	default:
		s.t.Errorf("screen: unexpected escape sequence %q", seq)
	}
}

// styleSequence checks the parameters of a style sequence.
func (s *screen) styleSequence(params, seq string) {
	for _, c := range params {
		if (c < '0' || c > '9') && c != ';' {
			s.t.Errorf("screen: unexpected style sequence %q", seq)
			return
		}
	}
}

// cursorUp moves the cursor up for a cursor up sequence.
func (s *screen) cursorUp(params, seq string) {
	n := 1
	if params != "" {
		value, err := strconv.Atoi(params)
		if err != nil || value < 1 {
			s.t.Errorf("screen: unexpected cursor up sequence %q", seq)
			return
		}
		n = value
	}
	s.row = max(s.row-n, 0)
}

// eraseSequence erases below for an erase sequence.
func (s *screen) eraseSequence(params, seq string) {
	if params != "" && params != "0" {
		s.t.Errorf("screen: unexpected erase sequence %q", seq)
		return
	}
	s.eraseBelow()
}

func (s *screen) put(r rune) {
	width := ansi.StringWidth(string(r))
	if width <= 0 {
		return
	}
	if s.width > 0 && (s.col >= s.width || s.col+width > s.width) {
		s.wraps++
		s.row++
		s.col = 0
	}
	if s.width > 0 && width > s.width {
		s.t.Errorf("screen: wide character does not fit width %d", s.width)
		return
	}
	s.ensureRow(s.row)
	cells := s.rows[s.row]
	cells[s.col] = string(r)
	for i := 1; i < width; i++ {
		cells[s.col+i] = ""
	}
	s.col += width
}

func (s *screen) ensureRow(row int) {
	for len(s.rows) <= row {
		s.rows = append(s.rows, make([]string, s.width))
	}
}

func (s *screen) eraseBelow() {
	if s.row >= len(s.rows) {
		return
	}
	cells := s.rows[s.row]
	for i := s.col; i < len(cells); i++ {
		cells[i] = ""
	}
	s.rows = s.rows[:s.row+1]
}

func (s *screen) lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines := make([]string, 0, len(s.rows))
	for _, cells := range s.rows {
		lines = append(lines, strings.TrimRight(strings.Join(cells, ""), " "))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (s *screen) text() string {
	return strings.Join(s.lines(), "\n")
}

func (s *screen) rawOutput() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.raw.String()
}

func (s *screen) wrapCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wraps
}
