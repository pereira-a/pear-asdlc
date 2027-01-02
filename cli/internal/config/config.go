// Package config reads the optional pear.yaml file of a project.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

// DefaultHarness is the harness that pear starts when pear.yaml names none.
const DefaultHarness = "pi"

// Config holds the settings of pear for one project.
type Config struct {
	Models   map[artifact.Phase]string
	Worktree Worktree
}

// Worktree holds the settings for making and preparing a task worktree.
type Worktree struct {
	Exclude []string
	Setup   []string
}

// file is the shape of pear.yaml. A missing key keeps its default.
type file struct {
	Harness  string            `yaml:"harness"`
	Models   map[string]string `yaml:"models"`
	Worktree struct {
		Exclude []string `yaml:"exclude"`
		Setup   string   `yaml:"setup"`
	} `yaml:"worktree"`
}

// Load reads pear.yaml in root. A missing or empty file gives the defaults.
func Load(root string) (Config, error) {
	cfg := Config{Models: defaultModels()}
	path := filepath.Join(root, "pear.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read pear.yaml: %w", err)
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("pear.yaml: %w", err)
	}
	if f.Harness != "" && f.Harness != DefaultHarness {
		return Config{}, fmt.Errorf("pear.yaml: field %q: unknown value %q, want %s", "harness", f.Harness, DefaultHarness)
	}
	for name, model := range f.Models {
		phase := artifact.Phase(name)
		if _, ok := cfg.Models[phase]; !ok {
			return Config{}, fmt.Errorf("pear.yaml: field %q: unknown phase %q", "models."+name, name)
		}
		if !validModel(model) {
			return Config{}, fmt.Errorf("pear.yaml: field %q: invalid model %q, want provider/id", "models."+name, model)
		}
		cfg.Models[phase] = model
	}
	exclude, err := normaliseExclude(f.Worktree.Exclude)
	if err != nil {
		return Config{}, err
	}
	setup, err := splitArgs(f.Worktree.Setup)
	if err != nil {
		return Config{}, fmt.Errorf("pear.yaml: field %q: %w", "worktree.setup", err)
	}
	cfg.Worktree = Worktree{Exclude: exclude, Setup: setup}
	return cfg, nil
}

// normaliseExclude checks the paths of worktree.exclude and returns them
// cleaned, relative to the project.
func normaliseExclude(paths []string) ([]string, error) {
	var out []string
	for _, path := range paths {
		if path == "" {
			return nil, fmt.Errorf("pear.yaml: field %q: path must not be empty", "worktree.exclude")
		}
		clean := filepath.Clean(path)
		if filepath.IsAbs(path) || !filepath.IsLocal(path) || clean == "." {
			return nil, fmt.Errorf("pear.yaml: field %q: path %q must be inside the project", "worktree.exclude", path)
		}
		out = append(out, filepath.ToSlash(clean))
	}
	return out, nil
}

// splitArgs splits a command at white space. Single and double quotes keep
// words together and are removed from the result.
func splitArgs(text string) ([]string, error) {
	var args []string
	var word strings.Builder
	inWord := false
	var quote rune
	for _, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
				continue
			}
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote = r
			inWord = true
		case unicode.IsSpace(r):
			if inWord {
				args = append(args, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote")
	}
	if inWord {
		args = append(args, word.String())
	}
	return args, nil
}

// Model returns the model for a phase. It returns "" for an unknown phase.
func (c Config) Model(phase artifact.Phase) string {
	return c.Models[phase]
}

// defaultDeepSeekModel is the default model of the phases that run with DeepSeek.
const defaultDeepSeekModel = "deepseek/deepseek-flash"

// defaultModels returns the model of each phase when pear.yaml names none.
func defaultModels() map[artifact.Phase]string {
	return map[artifact.Phase]string{
		artifact.PhaseIngest:    defaultDeepSeekModel,
		artifact.PhaseResearch:  defaultDeepSeekModel,
		artifact.PhasePlan:      "anthropic/claude-opus-5-6",
		artifact.PhaseImplement: defaultDeepSeekModel,
		artifact.PhaseVerify:    "anthropic/claude-opus-5-6",
		artifact.PhasePR:        defaultDeepSeekModel,
	}
}

// validModel reports whether model has the form provider/id.
func validModel(model string) bool {
	provider, id, ok := strings.Cut(model, "/")
	return ok && provider != "" && id != "" && !strings.Contains(id, "/")
}
