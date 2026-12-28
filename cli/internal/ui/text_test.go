package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestClean(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "color codes", in: "\x1b[31mred\x1b[m text", want: "red text"},
		{name: "window title", in: "\x1b]0;title\x07text", want: "text"},
		{name: "CRLF", in: "a\r\nb", want: "a\nb"},
		{name: "tabs", in: "a\tb", want: "a    b"},
		{name: "control characters", in: "a\x00\x07b\nc", want: "ab\nc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, clean(tc.in))
		})
	}
}

func TestWrapLines(t *testing.T) {
	t.Run("width 0 does not wrap", func(t *testing.T) {
		text := "one verylongwordthatwouldwrap and another line"
		assert.Equal(t, text, wrapLines(text, 0))
	})

	t.Run("long word wraps", func(t *testing.T) {
		got := wrapLines("abcdefghijkl", 10)
		assert.Equal(t, "abcdefghij\nkl", got)
	})

	t.Run("width 1 wraps each character", func(t *testing.T) {
		assert.Equal(t, "a\nb\nc", wrapLines("abc", 1))
	})

	t.Run("wide characters stay inside the width", func(t *testing.T) {
		got := wrapLines("你好世界", 4)
		assert.Equal(t, "你好\n世界", got)
		for _, line := range strings.Split(got, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 4)
		}
	})

	t.Run("words fit within the width", func(t *testing.T) {
		got := wrapLines("alpha beta gamma delta", 10)
		for _, line := range strings.Split(got, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 10)
		}
		assert.Contains(t, got, "\n")
	})
}

func TestWrapWords(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{name: "width 0 does not wrap", text: "alpha beta", width: 0, want: []string{"alpha beta"}},
		{name: "width 1", text: "abc", width: 1, want: []string{"a", "b", "c"}},
		{name: "AC-7 at line end", text: "see AC-7", width: 7, want: []string{"see", "AC-7"}},
		{name: "long word", text: "abcdefghij", width: 4, want: []string{"abcd", "efgh", "ij"}},
		{name: "wide characters", text: "你好世界", width: 4, want: []string{"你好", "世界"}},
		{name: "words fit", text: "alpha beta gamma", width: 10, want: []string{"alpha beta", "gamma"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, wrapWords(tc.text, tc.width))
		})
	}
}
