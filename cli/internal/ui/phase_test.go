package ui

import (
	"bytes"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
)

func waitTick(t *testing.T) {
	t.Helper()
	time.Sleep(150 * time.Millisecond)
	synctest.Wait()
}

func TestPhaseMovesElapsedTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newScreen(t, 80, 24)
		p := NewTerminal(sc, sc, func() (int, int, error) { return 80, 24, nil })
		ph, err := p.StartPhase("implement", "model", "")
		require.NoError(t, err)
		defer ph.Stop()

		time.Sleep(3 * time.Second)
		synctest.Wait()

		assert.Contains(t, sc.text(), "00:03")
		ph.Stop()
	})
}

func TestPhaseShowsActivityLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newScreen(t, 80, 24)
		p := NewTerminal(sc, sc, func() (int, int, error) { return 80, 24, nil })
		ph, err := p.StartPhase("implement", "model", "")
		require.NoError(t, err)
		defer ph.Stop()

		for i := 1; i <= 12; i++ {
			ph.Activity(activity.Activity{
				Kind: activity.KindTool, ID: fmt.Sprintf("t%d", i),
				Tool: "bash", Target: fmt.Sprintf("echo %d", i),
			})
		}
		ph.Activity(activity.Activity{Kind: activity.KindTool, ID: "fail", Tool: "bash", Target: "false"})
		ph.Activity(activity.Activity{Kind: activity.KindTool, ID: "fail", Tool: "bash", Target: "false", Failed: true})
		ph.Activity(activity.Activity{
			Kind: activity.KindRetry, Text: "529 overloaded",
			Attempt: 1, MaxAttempts: 3, Delay: 2 * time.Second,
		})
		waitTick(t)

		lines := sc.lines()
		require.Len(t, lines, 11)
		assert.Contains(t, lines[0], "● implement  running")
		assert.Contains(t, lines[0], "model")
		assert.Contains(t, sc.text(), "✗ failed: bash false")
		assert.Contains(t, sc.text(), "retry 1 of 3 in 2s: 529 overloaded")
		assert.NotContains(t, sc.text(), "bash echo 4")
		ph.Stop()
	})
}

func TestPhaseErasesLiveAreaWhenDone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newScreen(t, 80, 24)
		_, err := sc.Write([]byte("before\n"))
		require.NoError(t, err)
		p := NewTerminal(sc, sc, func() (int, int, error) { return 80, 24, nil })
		ph, err := p.StartPhase("implement", "model", "")
		require.NoError(t, err)
		defer ph.Stop()
		ph.Activity(activity.Activity{Kind: activity.KindMessage, ID: "m1", Text: "working"})
		waitTick(t)

		require.NoError(t, ph.Done("The final message."))

		assert.Equal(t, []string{
			"before",
			"✓ implement  done  00:00",
			"  ┃ The final message.",
		}, sc.lines())
	})
}

func TestPhaseStaysInsideTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, width := range []int{1, 10, 40} {
			sc := newScreen(t, width, 5)
			p := NewTerminal(sc, sc, func() (int, int, error) { return width, 5, nil })
			ph, err := p.StartPhase("implement", "model", "")
			require.NoError(t, err)
			ph.Activity(activity.Activity{
				Kind: activity.KindTool, ID: "long", Tool: "bash",
				Target: strings.Repeat("x", 100),
			})
			ph.Activity(activity.Activity{
				Kind: activity.KindTool, ID: "multi", Tool: "bash",
				Target: "echo one\necho two",
			})
			for i := 0; i < 6; i++ {
				ph.Activity(activity.Activity{
					Kind: activity.KindMessage, ID: fmt.Sprintf("m%d", i),
					Text: "你好世界你好世界你好世界",
				})
			}
			waitTick(t)

			assert.Equal(t, 0, sc.wrapCount(), "width %d wrapped a line", width)
			ph.Stop()
			assert.Empty(t, sc.lines(), "width %d left lines after stop", width)
		}
	})
}

func TestPhaseErasesWrappedLinesAfterResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var width atomic.Int32
		width.Store(80)
		sc := newScreen(t, 80, 24)
		p := NewTerminal(sc, sc, func() (int, int, error) {
			return int(width.Load()), 24, nil
		})
		ph, err := p.StartPhase("implement", "model", "")
		require.NoError(t, err)
		defer ph.Stop()
		ph.Activity(activity.Activity{
			Kind: activity.KindMessage, ID: "m1", Text: strings.Repeat("a", 60),
		})
		waitTick(t)

		width.Store(30)
		waitTick(t)

		assert.Contains(t, sc.rawOutput(), ansi.CursorUp(5))
		ph.Stop()
	})
}

func TestPhaseShowsFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := New(&out, &errOut)
		ph, err := p.StartPhase("implement", "model", "")
		require.NoError(t, err)
		ph.Activity(activity.Activity{
			Kind: activity.KindTool, ID: "fail", Tool: "bash", Target: "false", Failed: true,
		})

		require.NoError(t, ph.Fail("provider failed", "/tmp/phase.jsonl", "All the final message.\nSecond line."))

		assert.Contains(t, errOut.String(), "✗ implement  failed")
		assert.Contains(t, errOut.String(), "  Reason: provider failed")
		assert.Contains(t, errOut.String(), "  Last activity:")
		assert.Contains(t, errOut.String(), "  ┃ ✗ failed: bash false")
		assert.Contains(t, errOut.String(), "  Log: /tmp/phase.jsonl")
		assert.Contains(t, out.String(), "  ┃ All the final message.")
		assert.Contains(t, out.String(), "  ┃ Second line.")

		var outTwo, errTwo bytes.Buffer
		pTwo := New(&outTwo, &errTwo)
		phTwo, err := pTwo.StartPhase("implement", "model", "")
		require.NoError(t, err)
		require.NoError(t, phTwo.Fail("provider failed", "", "Only message."))
		assert.NotContains(t, errTwo.String(), "Log:")
		assert.Contains(t, outTwo.String(), "  ┃ Only message.")
	})
}

func TestPhaseWritesPlainLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out, errOut bytes.Buffer
		p := New(&out, &errOut)
		ph, err := p.StartPhase("implement", "model", "")
		require.NoError(t, err)
		ph.Activity(activity.Activity{Kind: activity.KindMessage, ID: "m1", Text: "working"})
		ph.Activity(activity.Activity{Kind: activity.KindTool, ID: "t1", Tool: "bash", Target: "echo hi"})
		ph.Activity(activity.Activity{
			Kind: activity.KindRetry, Text: "529 overloaded",
			Attempt: 1, MaxAttempts: 3, Delay: 2 * time.Second,
		})
		ph.Activity(activity.Activity{Kind: activity.KindCompaction, Text: "threshold"})

		require.NoError(t, ph.Done("The complete message."))

		all := out.String() + errOut.String()
		assert.NotContains(t, all, "\x1b")
		assert.NotContains(t, all, "\r")
		assert.Contains(t, errOut.String(), "● implement  running  model")
		assert.Contains(t, errOut.String(), "✓ implement  done")
		assert.Contains(t, out.String(), "  ┃ The complete message.")
		assert.NotContains(t, all, "working")
		assert.NotContains(t, all, "echo hi")
		assert.NotContains(t, all, "retry")
		assert.NotContains(t, all, "compacts the context")
	})
}
