package pi_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
)

const (
	successStream = `{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`
	errorStopStream = `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"partial"}],"stopReason":"error","errorMessage":"model failed"}}
{"type":"agent_settled","aborted":false}
`
	abortedStream = `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"partial"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":true}
`
	unsettledStream = `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"partial"}],"stopReason":"stop"}}
`
	retryStream = `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"first"}],"stopReason":"error","errorMessage":"retry me"}}
{"type":"agent_settled","aborted":true}
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"second"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`
)

func TestSkills(t *testing.T) {
	t.Run("skills in the response", func(t *testing.T) {
		capture := filepath.Join(t.TempDir(), "stdin")
		response := `{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[` +
			`{"name":"skill:pear-ingest","source":"skill"},` +
			`{"name":"fix-tests","source":"prompt"},` +
			`{"name":"skill:pear-plan","source":"skill"}]}}` + "\n"
		writeFakePi(t, fmt.Sprintf("cat > %s\ncat <<'RESPONSE'\n%sRESPONSE\nexit 0", capture, response))

		skills, err := pi.Skills(context.Background(), t.TempDir())

		require.NoError(t, err)
		assert.Equal(t, []string{"pear-ingest", "pear-plan"}, skills)
		got, err := os.ReadFile(capture)
		require.NoError(t, err)
		assert.Equal(t, "{\"id\":\"1\",\"type\":\"get_commands\"}\n", string(got))
	})

	t.Run("failed response", func(t *testing.T) {
		response := `{"id":"1","type":"response","command":"get_commands","success":false,"error":"no commands"}` + "\n"
		writeFakePi(t, fmt.Sprintf("cat >/dev/null\ncat <<'RESPONSE'\n%sRESPONSE\nexit 0", response))

		_, err := pi.Skills(context.Background(), t.TempDir())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "no commands")
	})

	t.Run("pi not in PATH", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())

		_, err := pi.Skills(context.Background(), t.TempDir())

		require.Error(t, err)
	})
}

func TestRun(t *testing.T) {
	cases := []struct {
		name     string
		stream   string
		stderr   string
		code     int
		wantText string
		wantErr  []string
	}{
		{
			name:     "success",
			stream:   successStream,
			wantText: "done",
		},
		{
			name:     "exit 0 with an error stop reason",
			stream:   errorStopStream,
			stderr:   "boom\n",
			wantText: "partial",
			wantErr:  []string{"error", "model failed", "boom"},
		},
		{
			name:     "aborted",
			stream:   abortedStream,
			wantText: "partial",
			wantErr:  []string{"aborted"},
		},
		{
			name:     "no agent_settled",
			stream:   unsettledStream,
			wantText: "partial",
			wantErr:  []string{"agent_settled"},
		},
		{
			name:     "retry after an error",
			stream:   retryStream,
			wantText: "second",
		},
		{
			name:     "exit 1",
			stream:   successStream,
			stderr:   "fatal\n",
			code:     1,
			wantText: "done",
			wantErr:  []string{"fatal"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			argsPath := filepath.Join(t.TempDir(), "args")
			logPath := filepath.Join(t.TempDir(), "logs", "plan-1.jsonl")
			writeFakePi(t, fakeBody(argsPath, tc.stream, tc.stderr, tc.code))

			text, err := pi.Run(context.Background(), pi.Session{
				Dir: dir, Model: "provider/model", Prompt: "prompt text", LogPath: logPath,
			})

			args, readErr := os.ReadFile(argsPath)
			require.NoError(t, readErr)
			assert.Equal(t, "--mode\njson\n--model\nprovider/model\nprompt text\n", string(args))

			logged, readErr := os.ReadFile(logPath)
			require.NoError(t, readErr)
			assert.Equal(t, tc.stream, string(logged))

			if len(tc.wantErr) > 0 {
				require.Error(t, err)
				for _, want := range tc.wantErr {
					assert.Contains(t, err.Error(), want)
				}
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantText, text)
		})
	}
}

func TestRunSetsReflogAction(t *testing.T) {
	dir := t.TempDir()
	gotPath := filepath.Join(t.TempDir(), "reflog")
	t.Setenv("GIT_REFLOG_ACTION", "old")
	writeFakePi(t, fmt.Sprintf("printf '%%s' \"$GIT_REFLOG_ACTION\" > %s\n%s", gotPath, fakeBody(filepath.Join(t.TempDir(), "args"), successStream, "", 0)))

	_, err := pi.Run(context.Background(), pi.Session{
		Dir: dir, Model: "provider/model", Prompt: "prompt",
	})
	require.NoError(t, err)
	got, readErr := os.ReadFile(gotPath)
	require.NoError(t, readErr)
	assert.Equal(t, git.ReflogAction, string(got))

	t.Run("Skills does not set it", func(t *testing.T) {
		gotPath := filepath.Join(t.TempDir(), "reflog-skills")
		response := `{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[]}}` + "\n"
		writeFakePi(t, fmt.Sprintf("printf '%%s' \"$GIT_REFLOG_ACTION\" > %s\ncat >/dev/null\ncat <<'RESPONSE'\n%sRESPONSE\n", gotPath, response))

		_, err := pi.Skills(context.Background(), t.TempDir())
		require.NoError(t, err)
		got, readErr := os.ReadFile(gotPath)
		require.NoError(t, readErr)
		assert.Equal(t, "old", string(got))
	})
}

func TestRunContinuesSession(t *testing.T) {
	dir := t.TempDir()
	argsPath := filepath.Join(t.TempDir(), "args")
	logPath := filepath.Join(t.TempDir(), "logs", "plan-1.jsonl")
	writeFakePi(t, fakeBody(argsPath, successStream, "", 0))

	text, err := pi.Run(context.Background(), pi.Session{
		Dir: dir, Model: "provider/model", SessionID: "s1", Prompt: "prompt text", LogPath: logPath,
	})

	require.NoError(t, err)
	assert.Equal(t, "done", text)
	args, readErr := os.ReadFile(argsPath)
	require.NoError(t, readErr)
	assert.Equal(t, "--mode\njson\n--model\nprovider/model\n--session\ns1\nprompt text\n", string(args))
}

func TestRunReportsMissingSession(t *testing.T) {
	cases := []struct {
		name        string
		stderr      string
		code        int
		wantMissing bool
	}{
		{
			name:        "no session found",
			stderr:      "No session found matching 's1'\n",
			code:        1,
			wantMissing: true,
		},
		{
			name:        "session in another project",
			stderr:      "Session found in different project: /old\n",
			code:        0,
			wantMissing: true,
		},
		{
			name:        "other failure",
			stderr:      "fatal\n",
			code:        1,
			wantMissing: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argsPath := filepath.Join(t.TempDir(), "args")
			stream := `{"type":"agent_start"}` + "\n"
			writeFakePi(t, fakeBody(argsPath, stream, tc.stderr, tc.code))

			_, err := pi.Run(context.Background(), pi.Session{
				Dir: t.TempDir(), Model: "provider/model", SessionID: "s1", Prompt: "prompt text",
			})

			require.Error(t, err)
			if tc.wantMissing {
				assert.ErrorIs(t, err, pi.ErrSessionNotFound)
			} else {
				assert.NotErrorIs(t, err, pi.ErrSessionNotFound)
			}
		})
	}
}

func TestRunReportsActivity(t *testing.T) {
	const settled = `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`
	cases := []struct {
		name   string
		stream string
		want   []activity.Activity
	}{
		{
			name: "message deltas and end share one ID",
			stream: `{"type":"agent_start"}
{"type":"message_start","message":{"role":"assistant","content":[]}}
{"type":"message_update","assistantMessageEvent":{"type":"text_start","contentIndex":0}}
{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"Hel"}}
{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"lo"}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Hello"}],"stopReason":"stop"}}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindMessage, ID: "message-1-0", Text: "Hel"},
				{Kind: activity.KindMessage, ID: "message-1-0", Text: "Hello"},
				{Kind: activity.KindMessage, ID: "message-1-0", Text: "Hello"},
			},
		},
		{
			name: "message_end without updates",
			stream: `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Hi"}],"stopReason":"stop"}}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindMessage, ID: "message-1-0", Text: "Hi"},
			},
		},
		{
			name: "user message, system message with string content and thinking block give no activity",
			stream: `{"type":"agent_start"}
{"type":"message_start","message":{"role":"user","content":"hi"}}
{"type":"message_end","message":{"role":"user","content":"hi"}}
{"type":"message_start","message":{"role":"system","content":"rules"}}
{"type":"message_end","message":{"role":"system","content":"rules"}}
{"type":"message_start","message":{"role":"assistant","content":[]}}
{"type":"message_update","assistantMessageEvent":{"type":"thinking_start","contentIndex":0}}
{"type":"message_update","assistantMessageEvent":{"type":"thinking_delta","contentIndex":0,"delta":"hmm"}}
{"type":"message_update","assistantMessageEvent":{"type":"thinking_end","contentIndex":0,"content":"hmm"}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hmm"}],"stopReason":"stop"}}
` + settled,
		},
		{
			name: "absolute path in the session directory becomes relative",
			stream: `{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"read","args":{"path":"{{DIR}}/pkg/file.go"}}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindTool, ID: "t1", Tool: "read", Target: "pkg/file.go"},
			},
		},
		{
			name: "bash uses the command as the target",
			stream: `{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"bash","args":{"command":"ls -la"}}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindTool, ID: "t1", Tool: "bash", Target: "ls -la"},
			},
		},
		{
			name: "grep uses the pattern and the path",
			stream: `{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"grep","args":{"pattern":"TODO","path":"pkg"}}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindTool, ID: "t1", Tool: "grep", Target: "TODO pkg"},
			},
		},
		{
			name: "unknown tool uses the compact JSON of the arguments",
			stream: `{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"custom","args":{"a":1,"b":2}}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindTool, ID: "t1", Tool: "custom", Target: `{"a":1,"b":2}`},
			},
		},
		{
			name: "failed tool keeps its ID and target",
			stream: `{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"bash","args":{"command":"echo hi"}}
{"type":"tool_execution_end","toolCallId":"t1","toolName":"bash","isError":true}
{"type":"tool_execution_start","toolCallId":"t2","toolName":"bash","args":{"command":"pwd"}}
{"type":"tool_execution_end","toolCallId":"t2","toolName":"bash","isError":false}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindTool, ID: "t1", Tool: "bash", Target: "echo hi"},
				{Kind: activity.KindTool, ID: "t1", Tool: "bash", Target: "echo hi", Failed: true},
				{Kind: activity.KindTool, ID: "t2", Tool: "bash", Target: "pwd"},
			},
		},
		{
			name: "retry events give the reason, the attempts and the delay",
			stream: `{"type":"agent_start"}
{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"529 overloaded"}
{"type":"summarization_retry_scheduled","attempt":2,"maxAttempts":2,"delayMs":1500,"errorMessage":"terminated"}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindRetry, Text: "529 overloaded", Attempt: 1, MaxAttempts: 3, Delay: 2 * time.Second},
				{Kind: activity.KindRetry, Text: "terminated", Attempt: 2, MaxAttempts: 2, Delay: 1500 * time.Millisecond},
			},
		},
		{
			name: "compaction gives the reason",
			stream: `{"type":"agent_start"}
{"type":"compaction_start","reason":"threshold"}
` + settled,
			want: []activity.Activity{
				{Kind: activity.KindCompaction, Text: "threshold"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stream := strings.ReplaceAll(tc.stream, "{{DIR}}", dir)
			argsPath := filepath.Join(t.TempDir(), "args")
			writeFakePi(t, fakeBody(argsPath, stream, "", 0))
			var got []activity.Activity

			_, err := pi.Run(context.Background(), pi.Session{
				Dir: dir, Model: "provider/model", Prompt: "prompt text",
				Activity: func(a activity.Activity) { got = append(got, a) },
			})

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRunStopsWhenContextEnds(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	marker := filepath.Join(t.TempDir(), "term")
	writeFakePi(t, fmt.Sprintf("touch %q\ntrap 'touch %q; exit 0' TERM\nwhile true; do sleep 0.05; done", started, marker))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := pi.Run(ctx, pi.Session{
			Dir: t.TempDir(), Model: "provider/model", Prompt: "prompt",
			LogPath: filepath.Join(t.TempDir(), "run.jsonl"),
		})
		done <- err
	}()

	require.Eventually(t, func() bool {
		_, err := os.Stat(started)
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop when the context ended")
	}
	_, err := os.Stat(marker)
	assert.NoError(t, err, "pi did not receive SIGTERM")
}

// writeFakePi writes an executable pi script to a temp folder and puts it first in PATH.
func writeFakePi(t *testing.T, body string) {
	t.Helper()

	dir := t.TempDir()
	script := "#!/bin/sh\n" + body + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pi"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// fakeBody gives a pi script that records its arguments, prints the stream and exits with code.
func fakeBody(argsPath, stream, stderr string, code int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "printf '%%s\\n' \"$@\" > %s\n", argsPath)
	if stderr != "" {
		fmt.Fprintf(&b, "cat >&2 <<'STDERR'\n%sSTDERR\n", stderr)
	}
	fmt.Fprintf(&b, "cat <<'STREAM'\n%sSTREAM\n", stream)
	fmt.Fprintf(&b, "exit %d", code)
	return b.String()
}
