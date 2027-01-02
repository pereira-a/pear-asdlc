package pi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStreamWriterWritesCompleteLinesAndPearTime(t *testing.T) {
	lines := []string{
		"{\"type\":\"session\",\"version\":3,\"id\":\"s1\"}\r\n",
		"\n",
		"not json at all\n",
		"{\"type\":\"tool_execution_update\",\"toolCallId\":\"t1\",\"partialResult\":\"running\"}\n",
		"{\"type\":\"tool_execution_start\",\"toolCallId\":\"t1\",\"toolName\":\"bash\"}\n",
		"{\"type\":\"auto_retry_start\",\"attempt\":1,\"maxAttempts\":2,\"delayMs\":5}\n",
		"{\"type\":\"auto_retry_end\",\"attempt\":1,\"success\":true}\n",
		"{\"type\":\"compaction_start\",\"reason\":\"threshold\"}\n",
		"{\"type\":\"compaction_end\",\"reason\":\"threshold\",\"aborted\":false}\n",
		"{\"type\":\"message_end\",\"message\":{\"role\":\"assistant\",\"content\":[{\"type\":\"text\",\"text\":\"done\"}],\"stopReason\":\"stop\"}}\r\n",
		"{\"type\":\"tool_execution_end\",\"toolCallId\":\"t1\",\"result\":\"final\"}\n",
		"{\"type\":\"agent_settled\",\"aborted\":false}",
	}
	var log bytes.Buffer
	w := newStreamWriter(&log, nil, nil)
	// Split the input across writes, including in the middle of lines.
	all := []byte(strings.Join(lines, ""))
	for i := 0; i < len(all); i += 7 {
		end := min(i+7, len(all))
		_, err := w.Write(all[i:end])
		require.NoError(t, err)
	}
	w.Close()

	var eventLines []string
	for _, line := range strings.SplitAfter(log.String(), "\n") {
		if line == "" {
			continue
		}
		var ev struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")), &ev) == nil && ev.Type == "pear_time" {
			var parsed struct {
				Type string    `json:"type"`
				At   time.Time `json:"at"`
			}
			require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(line)), &parsed))
			assert.Equal(t, "pear_time", parsed.Type)
			assert.False(t, parsed.At.IsZero())
			continue
		}
		eventLines = append(eventLines, line)
	}
	wantWithoutPearTime := strings.Join([]string{
		lines[0], lines[1], lines[2],
		lines[4], lines[5], lines[6], lines[7], lines[8], lines[9], lines[10], lines[11],
	}, "")
	assert.Equal(t, wantWithoutPearTime, strings.Join(eventLines, ""))

	// Every pear_time comes right before one of the six event types.
	split := strings.SplitAfter(log.String(), "\n")
	var pearLines int
	for i, line := range split {
		trimmed := strings.TrimRight(line, "\r\n")
		if !strings.Contains(trimmed, `"type":"pear_time"`) {
			continue
		}
		pearLines++
		require.Less(t, i+1, len(split))
		next := split[i+1]
		needs := []string{
			"tool_execution_start", "auto_retry_start", "auto_retry_end",
			"compaction_start", "compaction_end", "tool_execution_end",
		}
		if !slices.ContainsFunc(needs, func(kind string) bool {
			return strings.Contains(next, `"type":"`+kind+`"`)
		}) {
			t.Fatalf("pear_time not before an event that needs it: %q", next)
		}
	}
	assert.Equal(t, 6, pearLines)
	assert.NotContains(t, log.String(), "tool_execution_update")
}

func TestStreamWriterFlushesPartialLineAtEnd(t *testing.T) {
	var log bytes.Buffer
	w := newStreamWriter(&log, nil, nil)
	_, err := w.Write([]byte("{\"type\":\"session\",\"id\":\"s1\"}\npartial"))
	require.NoError(t, err)
	w.Close()
	assert.Equal(t, "{\"type\":\"session\",\"id\":\"s1\"}\npartial", log.String())
}

func TestStreamWriterReturnsLogError(t *testing.T) {
	w := newStreamWriter(brokenWriter{}, nil, nil)
	_, err := w.Write([]byte("one\ntwo\n"))
	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrClosed)
	w.Close()
}

type brokenWriter struct{}

func (brokenWriter) Write(p []byte) (int, error) { return 0, os.ErrClosed }

func TestStreamWriterLogKeepsLastSession(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "plan-20270102T091203.000Z.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	file, err := os.Create(path)
	require.NoError(t, err)
	w := newStreamWriter(file, nil, nil)
	_, err = w.Write([]byte("{\"type\":\"session\",\"version\":3,\"id\":\"s1\"}\n{\"type\":\"tool_execution_start\",\"toolCallId\":\"t1\"}\n"))
	require.NoError(t, err)
	w.Close()
	require.NoError(t, file.Close())

	got, err := LastSession(filepath.Join(dir, "logs"), "plan")
	require.NoError(t, err)
	assert.Equal(t, "s1", got.ID)
}
