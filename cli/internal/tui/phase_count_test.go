package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// phaseCounts returns the count of every row of a phase that has one.
func phaseCounts(t *testing.T, phase artifact.Phase, body string) map[string]string {
	t.Helper()
	content := "---\ntask_id: M11\nphase: " + string(phase) + "\nversion: 1\n---\n\n# Title\n\n" + body
	page := pageFromContent(t, phase, content, string(phase), pipeline.StateDone)
	counts := map[string]string{}
	for _, node := range allPhaseNodes(buildPhaseTree(page, "")) {
		if node.count != "" {
			counts[node.title] = node.count
		}
	}
	return counts
}

func TestPhaseCountsOnlyTheRealItemsOfASection(t *testing.T) {
	tests := []struct {
		phase artifact.Phase
		body  string
		want  map[string]string
	}{
		{
			phase: artifact.PhaseIngest,
			body: `## Acceptance criteria

| ID | Criterion (verbatim) | Status |
|----|----------------------|--------|
| AC-1 | One | active |
| AC-2 | Two | active |

## Scope

### In scope

| Part | Note |
|------|------|
| a | b |

## Hints for research

- a hint

## Custom

| Name | Value |
|------|-------|
| a | b |
`,
			want: map[string]string{
				"Acceptance criteria": "2", "Custom": "1",
			},
		},
		{
			phase: artifact.PhaseResearch,
			body: `## Constraints

| ID | Constraint | Source | Applies to |
|----|------------|--------|------------|
| C-1 | One | a | AC-1 |

### How they were found

| Type | Fields |
|------|--------|
| a | b |
| c | d |

## Tests

### Run

| Command | Result |
|---------|--------|
| a | b |
`,
			want: map[string]string{"Constraints": "1"},
		},
		{
			phase: artifact.PhasePlan,
			body: `## Approach

| Phase | Part |
|-------|------|
| P-1 | a |
| P-1 | b |

### Data model

| Type | Fields |
|------|--------|
| a | b |

### Known sections

| Phase | Heading |
|-------|---------|
| plan | a |
| plan | b |

## Test plan

| ID | Test | Location | Type | Proves |
|----|------|----------|------|--------|
| T-1 | One | a | unit | AC-1 |
| T-2 | Two | a | unit | AC-1 |

### Test cases

| Artifacts | Headings |
|-----------|----------|
| a | b |
| c | d |
| e | f |

## Phases and steps

### P-1: First

| Step | Instruction |
|------|-------------|
| S-1 | One |
| S-2 | Two |

| Case | Result |
|------|--------|
| a | b |

### P-2: Second

| Step | Instruction |
|------|-------------|
| S-3 | Three |

## Design

### Keys

| Key | Action |
|-----|--------|
| a | b |
`,
			want: map[string]string{
				"Plan phases": "3 steps", "First": "2 steps", "Second": "1 step",
				"Test plan": "2",
			},
		},
		{
			phase: artifact.PhaseImplement,
			body: `## Step log

| Step | Status | Files changed | Notes |
|------|--------|---------------|-------|
| S-1 | done | a | |
| S-2 | pending | | |

### Notes on the steps

| Case | Result |
|------|--------|
| a | b |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Lint | a | 0 | ok |
`,
			want: map[string]string{"Step log": "1 of 2", "Gate": "1"},
		},
		{
			phase: artifact.PhaseVerify,
			body: `## Findings

| ID | Severity | Finding | Evidence | Returns to |
|----|----------|---------|----------|------------|
| V-1 | note | One | a.go | plan |

### Terminal runs

| Terminal | Result |
|----------|--------|
| a | ok |
| b | ok |

## Acceptance criteria

| AC | Verdict | Test | Code | Notes |
|----|---------|------|------|-------|
| AC-1 | met | t | c | |

### Manual checks

| Case | Result |
|------|--------|
| a | b |

## Gate (re-run)

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Lint | a | 0 | ok |

## Weakened checks

none found
`,
			want: map[string]string{
				"Notes": "1", "Other criteria": "1 of 1 met", "Gate, run again": "1 of 1 pass",
			},
		},
		{
			phase: artifact.PhasePR,
			body: `## Conventions used

| Part | Source |
|------|--------|
| Title | a |

## Title

` + "`feat: x`" + `

## Description

### Changes

| File | Change |
|------|--------|
| a | b |
`,
			want: map[string]string{"Conventions used": "1"},
		},
	}
	for _, tc := range tests {
		t.Run(string(tc.phase), func(t *testing.T) {
			assert.Equal(t, tc.want, phaseCounts(t, tc.phase, tc.body))
		})
	}
}
