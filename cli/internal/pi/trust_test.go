package pi_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
)

func TestTrustOption(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		folder  string
		want    string
		wantErr bool
	}{
		{name: "trusted folder", data: `{"/repo": true}`, folder: "/repo", want: "--approve"},
		{name: "refused folder", data: `{"/repo": false}`, folder: "/repo", want: "--no-approve"},
		{name: "null then parent true", data: `{"/repo/sub": null, "/repo": true}`, folder: "/repo/sub", want: "--approve"},
		{name: "nearest decision wins", data: `{"/repo/sub": false, "/repo": true}`, folder: "/repo/sub", want: "--no-approve"},
		{name: "parent decision", data: `{"/repo": true}`, folder: "/repo/sub/deep", want: "--approve"},
		{name: "no decision", data: `{"/other": true}`, folder: "/repo", want: ""},
		{name: "empty object", data: `{}`, folder: "/repo", want: ""},
		{name: "invalid json", data: `{`, folder: "/repo", wantErr: true},
		{name: "not an object", data: `[]`, folder: "/repo", wantErr: true},
		{name: "null top level", data: `null`, folder: "/repo", wantErr: true},
		{name: "wrong value", data: `{"/repo": "yes"}`, folder: "/repo", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pi.TrustOption([]byte(tc.data), tc.folder)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRunPassesTrustOption(t *testing.T) {
	cases := []struct {
		name     string
		trust    string
		dirEqual bool
		parent   bool
		wantArgs string
	}{
		{
			name:     "trusted worktree with session",
			trust:    `{"{{CHECKOUT}}": true}`,
			wantArgs: "--mode\njson\n--model\nprovider/model\n--session\ns1\n--approve\nprompt text\n",
		},
		{
			name:     "refused worktree",
			trust:    `{"{{CHECKOUT}}": false}`,
			wantArgs: "--mode\njson\n--model\nprovider/model\n--session\ns1\n--no-approve\nprompt text\n",
		},
		{
			name:     "no decision",
			trust:    `{}`,
			wantArgs: "--mode\njson\n--model\nprovider/model\n--session\ns1\nprompt text\n",
		},
		{
			name:     "parent decision",
			trust:    `{"{{PARENT}}": true}`,
			parent:   true,
			wantArgs: "--mode\njson\n--model\nprovider/model\n--session\ns1\n--approve\nprompt text\n",
		},
		{
			name:     "checkout gets no option",
			trust:    `{"{{CHECKOUT}}": true}`,
			dirEqual: true,
			wantArgs: "--mode\njson\n--model\nprovider/model\n--session\ns1\nprompt text\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			parent := t.TempDir()
			checkout := t.TempDir()
			if tc.parent {
				checkout = filepath.Join(parent, "child")
				require.NoError(t, os.MkdirAll(checkout, 0o755))
			}
			dir := t.TempDir()
			if tc.dirEqual {
				dir = checkout
			}
			trust := strings.ReplaceAll(tc.trust, "{{CHECKOUT}}", checkout)
			trust = strings.ReplaceAll(trust, "{{PARENT}}", parent)
			trustPath := filepath.Join(home, ".pi", "agent", "trust.json")
			require.NoError(t, os.MkdirAll(filepath.Dir(trustPath), 0o755))
			require.NoError(t, os.WriteFile(trustPath, []byte(trust), 0o644))
			argsPath := filepath.Join(t.TempDir(), "args")
			writeFakePi(t, fakeBody(argsPath, successStream, "", 0))

			_, err := pi.Run(context.Background(), pi.Session{
				Dir: dir, Model: "provider/model", SessionID: "s1", Prompt: "prompt text",
				TrustFolder: checkout,
			})

			require.NoError(t, err)
			args, err := os.ReadFile(argsPath)
			require.NoError(t, err)
			assert.Equal(t, tc.wantArgs, string(args))
		})
	}
}

func TestRunNoticesBrokenTrustFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	checkout := t.TempDir()
	trustPath := filepath.Join(home, ".pi", "agent", "trust.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(trustPath), 0o755))
	require.NoError(t, os.WriteFile(trustPath, []byte("{broken"), 0o644))
	argsPath := filepath.Join(t.TempDir(), "args")
	writeFakePi(t, fakeBody(argsPath, successStream, "", 0))
	var notices []string

	_, err := pi.Run(context.Background(), pi.Session{
		Dir: t.TempDir(), Model: "provider/model", Prompt: "prompt text",
		TrustFolder: checkout,
		Notice:      func(text string) { notices = append(notices, text) },
	})

	require.NoError(t, err)
	require.Len(t, notices, 1)
	assert.Contains(t, notices[0], "pear could not read the pi trust file")
	args, err := os.ReadFile(argsPath)
	require.NoError(t, err)
	assert.Equal(t, "--mode\njson\n--model\nprovider/model\nprompt text\n", string(args))
}
