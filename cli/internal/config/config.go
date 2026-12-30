// Package config reads the optional pear.yaml file of a project.
package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

// DefaultHarness is the harness that pear starts when pear.yaml names none.
const DefaultHarness = "pi"

// Config holds the settings of pear for one project.
type Config struct {
	Models map[artifact.Phase]string
}

// file is the shape of pear.yaml. A missing key keeps its default.
type file struct {
	Harness string            `yaml:"harness"`
	Models  map[string]string `yaml:"models"`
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
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("pear.yaml: %w", err)
	}
	if f.Harness != "" {
		if f.Harness != DefaultHarness {
			return Config{}, fmt.Errorf("pear.yaml: field %q: unknown value %q, want %s", "harness", f.Harness, DefaultHarness)
		}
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
	return cfg, nil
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
