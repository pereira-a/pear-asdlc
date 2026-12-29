package ui

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func keyPress(code rune, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: mod}
}

func typed(r rune) tea.KeyPressMsg {
	if r == ' ' {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func typedText(s string) []tea.Msg {
	msgs := make([]tea.Msg, 0, len(s))
	for _, r := range s {
		msgs = append(msgs, typed(r))
	}
	return msgs
}

func messages(parts ...any) []tea.Msg {
	var msgs []tea.Msg
	for _, part := range parts {
		switch p := part.(type) {
		case string:
			msgs = append(msgs, typedText(p)...)
		case []tea.Msg:
			msgs = append(msgs, p...)
		default:
			if msg, ok := part.(tea.Msg); ok {
				msgs = append(msgs, msg)
			}
		}
	}
	return msgs
}

func newTerminalInputPrinter(width, height int) *Printer {
	return NewTerminal(&strings.Builder{}, &strings.Builder{}, func() (int, int, error) {
		return width, height, nil
	})
}

func TestInputModelUpdate(t *testing.T) {
	shiftEnter := keyPress(tea.KeyEnter, tea.ModShift)
	altEnter := keyPress(tea.KeyEnter, tea.ModAlt)
	ctrlEnter := keyPress(tea.KeyEnter, tea.ModCtrl)
	ctrlJ := keyPress('j', tea.ModCtrl)
	enter := keyPress(tea.KeyEnter, 0)
	ctrlD := keyPress('d', tea.ModCtrl)
	ctrlC := keyPress('c', tea.ModCtrl)

	manyNewlines := make([]tea.Msg, 0, 200)
	for range 200 {
		manyNewlines = append(manyNewlines, shiftEnter)
	}

	cases := []struct {
		name      string
		messages  []tea.Msg
		wantValue string
		wantDone  bool
		wantErr   error
		wantQuit  bool
	}{
		{
			name:      "enter ends the input",
			messages:  messages("hello", enter),
			wantValue: "hello",
			wantDone:  true,
			wantQuit:  true,
		},
		{
			name:      "ctrl+d cancels",
			messages:  messages("hello", ctrlD),
			wantValue: "hello",
			wantDone:  true,
			wantErr:   ErrCancelled,
			wantQuit:  true,
		},
		{
			name:      "ctrl+c interrupts",
			messages:  messages("hello", ctrlC),
			wantValue: "hello",
			wantDone:  true,
			wantErr:   ErrInterrupted,
			wantQuit:  true,
		},
		{
			name:      "shift+enter adds a line",
			messages:  messages("a", shiftEnter, "b"),
			wantValue: "a\nb",
			wantErr:   ErrInterrupted,
		},
		{
			name:      "alt+enter adds a line",
			messages:  messages("a", altEnter, "b"),
			wantValue: "a\nb",
			wantErr:   ErrInterrupted,
		},
		{
			name:      "ctrl+enter adds a line",
			messages:  messages("a", ctrlEnter, "b"),
			wantValue: "a\nb",
			wantErr:   ErrInterrupted,
		},
		{
			name:      "ctrl+j adds a line",
			messages:  messages("a", ctrlJ, "b"),
			wantValue: "a\nb",
			wantErr:   ErrInterrupted,
		},
		{
			name:      "paste with several lines",
			messages:  messages(tea.PasteMsg{Content: "one\ntwo"}),
			wantValue: "one\ntwo",
			wantErr:   ErrInterrupted,
		},
		{
			name:      "empty line between two lines",
			messages:  messages("a", shiftEnter, shiftEnter, "b"),
			wantValue: "a\n\nb",
			wantErr:   ErrInterrupted,
		},
		{
			name:      "left moves the cursor",
			messages:  messages("ab", keyPress(tea.KeyLeft, 0), "X", tea.PasteMsg{Content: "YZ"}, shiftEnter, enter),
			wantValue: "aXYZ\nb",
			wantDone:  true,
			wantQuit:  true,
		},
		{
			name:      "up moves the cursor",
			messages:  messages("one", shiftEnter, "two", keyPress(tea.KeyUp, 0), "X", tea.PasteMsg{Content: "Y"}, shiftEnter, enter),
			wantValue: "oneXY\n\ntwo",
			wantDone:  true,
			wantQuit:  true,
		},
		{
			name:      "home moves the cursor",
			messages:  messages("hello", keyPress(tea.KeyHome, 0), "A", tea.PasteMsg{Content: "B"}, shiftEnter, enter),
			wantValue: "AB\nhello",
			wantDone:  true,
			wantQuit:  true,
		},
		{
			name:      "200 lines in 24 terminal rows",
			messages:  manyNewlines,
			wantValue: strings.Repeat("\n", 200),
			wantErr:   ErrInterrupted,
		},
		{
			name:      "a message after the end changes nothing",
			messages:  messages("a", enter, "b"),
			wantValue: "a",
			wantDone:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := newInputModel(newTerminalInputPrinter(80, 24))
			var last tea.Cmd
			for i, m := range tc.messages {
				updated, cmd := model.Update(m)
				var ok bool
				model, ok = updated.(inputModel)
				require.True(t, ok, "Update did not return an inputModel")
				if i == len(tc.messages)-1 {
					last = cmd
				}
			}
			assert.Equal(t, tc.wantValue, model.area.Value())
			assert.Equal(t, tc.wantDone, model.done)
			if tc.wantErr == nil {
				assert.NoError(t, model.err)
			} else {
				assert.ErrorIs(t, model.err, tc.wantErr)
			}
			if tc.wantQuit {
				assert.True(t, isQuit(last), "last update did not quit")
			} else {
				assert.False(t, isQuit(last), "last update quit")
			}
		})
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	_, ok := msg.(tea.QuitMsg)
	return ok
}

func strippedRows(content string) []string {
	return strings.Split(ansi.Strip(content), "\n")
}

func linesValue(count int) string {
	lines := make([]string, 0, count)
	for i := range count {
		lines = append(lines, fmt.Sprintf("line-%02d", i))
	}
	return strings.Join(lines, "\n")
}

func TestInputModelShowsKeys(t *testing.T) {
	t.Run("key text before and after writing", func(t *testing.T) {
		model := newInputModel(newTerminalInputPrinter(80, 24))
		rows := strippedRows(model.View().Content)
		require.Contains(t, rows[0], keyText)

		model = updateModel(t, model, tea.PasteMsg{Content: "hello"})
		rows = strippedRows(model.View().Content)
		require.Contains(t, rows[0], keyText)
	})

	t.Run("key text and cursor row in 10 terminal rows", func(t *testing.T) {
		model := newInputModel(newTerminalInputPrinter(80, 10))
		model = updateModel(t, model, tea.PasteMsg{Content: linesValue(30)})
		view := model.View()
		rows := strippedRows(view.Content)
		require.LessOrEqual(t, len(rows), 9)
		require.Contains(t, rows[0], keyText)
		require.NotNil(t, view.Cursor)
		require.GreaterOrEqual(t, view.Cursor.Y, 1)
		require.Less(t, view.Cursor.Y, len(rows))
		require.Contains(t, rows[view.Cursor.Y], "line-29")
	})

	t.Run("ctrl+home shows the first line", func(t *testing.T) {
		model := newInputModel(newTerminalInputPrinter(80, 10))
		model = updateModel(t, model, tea.PasteMsg{Content: linesValue(30)})
		model = updateModel(t, model, keyPress(tea.KeyHome, tea.ModCtrl))
		view := model.View()
		rows := strippedRows(view.Content)
		require.LessOrEqual(t, len(rows), 9)
		require.Contains(t, rows[0], keyText)
		require.NotNil(t, view.Cursor)
		require.Less(t, view.Cursor.Y, len(rows))
		require.Contains(t, rows[view.Cursor.Y], "line-00")
	})

	t.Run("narrow width wraps the key text", func(t *testing.T) {
		model := newInputModel(newTerminalInputPrinter(20, 24))
		view := model.View()
		rows := strippedRows(view.Content)
		require.Greater(t, len(model.keyRows), 1)
		require.GreaterOrEqual(t, len(rows), len(model.keyRows))
		var parts []string
		for i := range len(model.keyRows) {
			require.Less(t, i, len(rows))
			parts = append(parts, strings.TrimPrefix(rows[i], "  "))
		}
		require.Equal(t, keyText, strings.Join(strings.Fields(strings.Join(parts, " ")), " "))
		require.NotNil(t, view.Cursor)
		require.GreaterOrEqual(t, view.Cursor.Y, len(model.keyRows))
	})

	t.Run("after enter the content is empty", func(t *testing.T) {
		model := newInputModel(newTerminalInputPrinter(80, 24))
		model = updateModel(t, model, tea.PasteMsg{Content: "hello"})
		model = updateModel(t, model, keyPress(tea.KeyEnter, 0))
		view := model.View()
		require.Equal(t, "", view.Content)
	})
}

func updateModel(t *testing.T, model inputModel, msg tea.Msg) inputModel {
	t.Helper()
	updated, _ := model.Update(msg)
	next, ok := updated.(inputModel)
	require.True(t, ok, "Update did not return an inputModel")
	return next
}

func runInputFromPipe(t *testing.T, input string) (string, error) {
	t.Helper()
	r, w := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.WriteString(w, input)
	}()
	model := newInputModel(NewTerminal(&bytes.Buffer{}, &bytes.Buffer{}, func() (int, int, error) { return 80, 24, nil }))
	text, err := runInput(model, r, tea.WithWindowSize(80, 24))
	_ = r.Close()
	_ = w.Close()
	<-done
	return text, err
}

func TestRunInput(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantErr  error
	}{
		{
			name:     "shift+enter and alt+enter",
			input:    "one\x1b[13;2utwo\x1b[27;2;13~three\r",
			wantText: "one\ntwo\nthree",
		},
		{
			name:     "shifted letters",
			input:    "\x1b[65;2u\x1b[32;2ub\r",
			wantText: "A b",
		},
		{
			name:     "bracketed paste",
			input:    "\x1b[200~one\ntwo\x1b[201~\r",
			wantText: "one\ntwo",
		},
		{
			name:    "ctrl+d cancels",
			input:   "a\x04",
			wantErr: ErrCancelled,
		},
		{
			name:    "kitty ctrl+d cancels",
			input:   "a\x1b[100;5u",
			wantErr: ErrCancelled,
		},
		{
			name:    "ctrl+c interrupts",
			input:   "a\x03",
			wantErr: ErrInterrupted,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, err := runInputFromPipe(t, tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, "", text)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantText, text)
		})
	}
}

func TestReadTextWithoutTerminal(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantRest string
		wantErr  error
	}{
		{
			name:     "line with LF",
			input:    "one\ntwo\n",
			wantText: "one",
			wantRest: "two\n",
		},
		{
			name:     "line with CRLF",
			input:    "one\r\ntwo\n",
			wantText: "one",
			wantRest: "two\n",
		},
		{
			name:    "input without LF",
			input:   "one",
			wantErr: ErrCancelled,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			p := New(&out, &errOut)
			in := bufio.NewReader(strings.NewReader(tc.input))
			text, err := p.ReadText(in, strings.NewReader(""))
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, "", text)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.wantText, text)
				rest, readErr := in.ReadString('\n')
				require.NoError(t, readErr)
				assert.Equal(t, tc.wantRest, rest)
			}
			assert.Contains(t, out.String(), keyTextNoTerminal)
			assert.NotContains(t, out.String(), "\x1b")
		})
	}
}
