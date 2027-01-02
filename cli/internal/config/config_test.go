package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
)

func TestLoad(t *testing.T) {
	t.Run("no file", func(t *testing.T) {
		cfg, err := config.Load(t.TempDir())

		require.NoError(t, err)
		assert.Equal(t, "deepseek/deepseek-flash", cfg.Model(artifact.PhaseIngest))
		assert.Equal(t, "deepseek/deepseek-flash", cfg.Model(artifact.PhaseResearch))
		assert.Equal(t, "anthropic/claude-opus-5-6", cfg.Model(artifact.PhasePlan))
		assert.Equal(t, "deepseek/deepseek-flash", cfg.Model(artifact.PhaseImplement))
		assert.Equal(t, "anthropic/claude-opus-5-6", cfg.Model(artifact.PhaseVerify))
		assert.Equal(t, "deepseek/deepseek-flash", cfg.Model(artifact.PhasePR))
	})

	t.Run("empty file", func(t *testing.T) {
		cfg, err := config.Load(writeConfig(t, ""))

		require.NoError(t, err)
		assert.Equal(t, "anthropic/claude-opus-5-6", cfg.Model(artifact.PhasePlan))
	})

	t.Run("one model", func(t *testing.T) {
		cfg, err := config.Load(writeConfig(t, "harness: pi\nmodels:\n  plan: other/model\n"))

		require.NoError(t, err)
		assert.Equal(t, "other/model", cfg.Model(artifact.PhasePlan))
		assert.Equal(t, "deepseek/deepseek-flash", cfg.Model(artifact.PhaseIngest))
	})

	t.Run("worktree settings", func(t *testing.T) {
		cfg, err := config.Load(writeConfig(t, "worktree:\n  exclude: [data/, build/output]\n  setup: uv sync --group 'dev tools' \"--frozen\"\n"))

		require.NoError(t, err)
		assert.Equal(t, []string{"data", "build/output"}, cfg.Worktree.Exclude)
		assert.Equal(t, []string{"uv", "sync", "--group", "dev tools", "--frozen"}, cfg.Worktree.Setup)
	})

	t.Run("no worktree settings", func(t *testing.T) {
		cfg, err := config.Load(writeConfig(t, ""))

		require.NoError(t, err)
		assert.Empty(t, cfg.Worktree.Exclude)
		assert.Empty(t, cfg.Worktree.Setup)
	})

	cases := []struct {
		name    string
		content string
		wantErr []string
	}{
		{
			name:    "unknown key",
			content: "unknown: value\n",
			wantErr: []string{"pear.yaml", "unknown"},
		},
		{
			name:    "unknown phase",
			content: "models:\n  deploy: provider/id\n",
			wantErr: []string{"pear.yaml", "deploy"},
		},
		{
			name:    "unknown harness",
			content: "harness: claude\n",
			wantErr: []string{"pear.yaml", "harness"},
		},
		{
			name:    "model without provider",
			content: "models:\n  plan: claude-opus\n",
			wantErr: []string{"pear.yaml", "plan"},
		},
		{
			name:    "unknown worktree key",
			content: "worktree:\n  other: value\n",
			wantErr: []string{"pear.yaml", "other"},
		},
		{
			name:    "exclude absolute",
			content: "worktree:\n  exclude: [/tmp/data]\n",
			wantErr: []string{`pear.yaml: field "worktree.exclude"`},
		},
		{
			name:    "exclude empty",
			content: "worktree:\n  exclude: [\"\"]\n",
			wantErr: []string{`pear.yaml: field "worktree.exclude"`},
		},
		{
			name:    "exclude outside",
			content: "worktree:\n  exclude: [../data, a/../../b]\n",
			wantErr: []string{`pear.yaml: field "worktree.exclude"`},
		},
		{
			name:    "exclude root folder",
			content: "worktree:\n  exclude: [\".\"]\n",
			wantErr: []string{`pear.yaml: field "worktree.exclude"`},
		},
		{
			name:    "setup open quote",
			content: "worktree:\n  setup: echo \"uv sync\n",
			wantErr: []string{`pear.yaml: field "worktree.setup"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Load(writeConfig(t, tc.content))

			require.Error(t, err)
			for _, want := range tc.wantErr {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "pear.yaml"), []byte(content), 0o644))
	return root
}
