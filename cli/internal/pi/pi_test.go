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
			name:    "exit 0 with an error stop reason",
			stream:  errorStopStream,
			stderr:  "boom\n",
			wantErr: []string{"error", "model failed", "boom"},
		},
		{
			name:    "aborted",
			stream:  abortedStream,
			wantErr: []string{"aborted"},
		},
		{
			name:    "no agent_settled",
			stream:  unsettledStream,
			wantErr: []string{"agent_settled"},
		},
		{
			name:     "retry after an error",
			stream:   retryStream,
			wantText: "second",
		},
		{
			name:    "exit 1",
			stream:  successStream,
			stderr:  "fatal\n",
			code:    1,
			wantErr: []string{"fatal"},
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
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantText, text)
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

func TestOpen(t *testing.T) {
	t.Run("arguments without --mode", func(t *testing.T) {
		argsPath := filepath.Join(t.TempDir(), "args")
		writeFakePi(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %s\nexit 0", argsPath))

		err := pi.Open(context.Background(), pi.Session{
			Dir: t.TempDir(), Model: "provider/model", Prompt: "hello",
		})

		require.NoError(t, err)
		data, readErr := os.ReadFile(argsPath)
		require.NoError(t, readErr)
		assert.Equal(t, "--model\nprovider/model\nhello\n", string(data))
		assert.NotContains(t, strings.Split(string(data), "\n"), "--mode")
	})

	t.Run("exit 1 gives an error", func(t *testing.T) {
		writeFakePi(t, "exit 1")

		err := pi.Open(context.Background(), pi.Session{
			Dir: t.TempDir(), Model: "provider/model", Prompt: "hello",
		})

		require.Error(t, err)
	})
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
