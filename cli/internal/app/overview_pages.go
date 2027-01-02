package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// PhasePage is all the data of one phase page.
type PhasePage struct {
	Phase    artifact.Phase
	Exists   bool
	Version  int
	Model    string
	Path     string
	State    string
	Symbol   pipeline.State
	GateLine string
	Warning  string
	Choices  []string
	Outline  outline.Outline
	Problem  string
	Raw      string
	Facts    []string
	// Unread marks a file of a running task that pear cannot read yet.
	Unread bool
}

// pageInput holds what the page builder needs from one read. ov has the run
// state already applied.
type pageInput struct {
	dir       string
	task      artifact.Task
	ov        Overview
	run       RunStatus
	action    pipeline.Action
	outlines  map[artifact.Phase]outline.Outline
	totalText string
	commits   []gateview.Commit
}

// readOutlines returns the outline of every phase document.
func readOutlines(docs artifact.Documents) map[artifact.Phase]outline.Outline {
	outlines := make(map[artifact.Phase]outline.Outline, len(artifact.Phases()))
	for _, phase := range artifact.Phases() {
		outlines[phase] = outline.Read(docs[phase])
	}
	return outlines
}

// phasePages builds the six phase pages of one read.
func phasePages(in pageInput) []PhasePage {
	// While an agent works, no gate waits for the user.
	if in.run.Running {
		in.action = pipeline.Action{}
	}
	pages := make([]PhasePage, 0, len(in.ov.Phases))
	for _, phase := range in.ov.Phases {
		pages = append(pages, phasePage(in, phase.PhaseStatus))
	}
	return pages
}

// phasePage builds the page of one phase.
func phasePage(in pageInput, ps pipeline.PhaseStatus) PhasePage {
	phase := ps.Phase
	doc := in.task.Documents[phase]
	page := PhasePage{
		Phase:   phase,
		Exists:  doc != nil && doc.Exists(),
		Version: ps.Version,
		Model:   documentField(doc, "model"),
		Path:    filepath.Join(in.dir, phase.File()),
		Outline: in.outlines[phase],
	}
	page.Unread = in.run.Running && !page.Exists && fileExists(page.Path)
	page.State, page.Symbol = pageState(in.task, ps, in.action, in.totalText)
	if in.run.Failed && in.run.HasPhase && in.run.Phase == phase {
		page.State, page.Symbol = in.ov.State, pipeline.StateFailed
	}
	if ps.State == pipeline.StateOutOfDate {
		page.Warning = fmt.Sprintf("%s is out of date: %s", phase, ps.Reason)
	}
	if in.action.Kind == pipeline.ActionAsk && gatePhase(in.action) == phase {
		page.Choices = choiceLabels(in.action)
		if in.action.Gate == pipeline.GatePlanReview && phase == artifact.PhasePlan {
			page.GateLine = "Approve accepts every proposal that you leave as it is."
		}
	}
	page.Facts = pageFacts(in.task, phase, len(in.commits))
	return page
}

// pageState returns the state text and symbol of one phase page.
func pageState(task artifact.Task, ps pipeline.PhaseStatus, action pipeline.Action, totalText string) (string, pipeline.State) {
	if action.Kind == pipeline.ActionAsk && gatePhase(action) == ps.Phase {
		state, symbol := gateState(task, action)
		switch action.Gate {
		case pipeline.GateQuestions:
			if totalText != "" {
				state += ", " + totalText + " for you"
			}
		case pipeline.GateFailed:
			state += ", needs you"
		}
		return state, symbol
	}
	return passivePageState(task, ps)
}

// passivePageState returns the state text and symbol of a phase that has no gate.
func passivePageState(task artifact.Task, ps pipeline.PhaseStatus) (string, pipeline.State) {
	phase := ps.Phase
	switch ps.State {
	case pipeline.StateDone, pipeline.StateApproved:
		if phase == artifact.PhaseVerify && task.Verify != nil {
			if word := verdictWord(task.Verify.Verdict); word != "" {
				return "verify " + word, ps.State
			}
		}
		return string(phase) + " done", ps.State
	case pipeline.StateOutOfDate:
		return string(phase) + " out of date", ps.State
	case pipeline.StateInProgress:
		return string(phase) + " in progress", ps.State
	case pipeline.StateSkipped:
		if phase == artifact.PhaseVerify {
			return "verify skipped", ps.State
		}
		return string(phase) + " skipped", ps.State
	case pipeline.StateFailed:
		if phase == artifact.PhaseVerify && task.Verify != nil {
			if word := verdictWord(task.Verify.Verdict); word != "" {
				return "verify " + word, ps.State
			}
		}
		return string(phase) + " failed", ps.State
	case pipeline.StateBlocked:
		return string(phase) + " blocked", ps.State
	case pipeline.StateNeedsReview:
		return string(phase) + " needs review", ps.State
	case pipeline.StateNotStarted:
		return string(phase) + " not started", ps.State
	default:
		return string(phase) + " " + string(ps.State), ps.State
	}
}

// verdictWord returns the word of a verify verdict for a state line.
func verdictWord(verdict artifact.Verdict) string {
	switch verdict {
	case artifact.VerdictGo:
		return "GO"
	case artifact.VerdictNoGo:
		return "NO_GO"
	case artifact.VerdictSkipped:
		return "skipped"
	default:
		return ""
	}
}

// pageFacts returns the short lines under the state of a phase page.
func pageFacts(task artifact.Task, phase artifact.Phase, commits int) []string {
	switch phase {
	case artifact.PhaseVerify:
		return verifyFacts(task.Verify)
	case artifact.PhasePR:
		return prFacts(task.PR, commits)
	default:
		return nil
	}
}

// verifyFacts returns the facts of a verify artifact.
func verifyFacts(verify *artifact.Verify) []string {
	if verify == nil {
		return nil
	}
	var facts []string
	if verify.ReturnsTo != "" {
		facts = append(facts, "Returns to  "+string(verify.ReturnsTo))
	}
	if verify.NoGoCount > 0 {
		facts = append(facts, "NO_GO in a row  "+strconv.Itoa(verify.NoGoCount))
	}
	if verify.VerifiedCommit != "" {
		facts = append(facts, "Verified commit  "+git.ShortHash(verify.VerifiedCommit))
	}
	return facts
}

// prFacts returns the facts of a pull request artifact.
func prFacts(pr *artifact.PR, commits int) []string {
	if pr == nil {
		return nil
	}
	var facts []string
	if pr.Head != "" && pr.Base != "" && pr.State != "" {
		value := strings.Join([]string{
			pr.State + " pull request", pr.Head + " → " + pr.Base,
			alwaysCountPhrase(commits, "commit"),
		}, ", ")
		facts = append(facts, "Opens as  "+value)
	}
	if pr.Failure != "" {
		facts = append(facts, "Failure  "+pr.Failure)
	}
	return facts
}

// documentField returns the raw value of a frontmatter field, or "".
func documentField(doc *artifact.Document, name string) string {
	if doc == nil {
		return ""
	}
	for _, field := range doc.Fields() {
		if field.Name == name {
			return strings.TrimSpace(field.Value)
		}
	}
	return ""
}

// documentVersion returns the version field of a document, or 0.
func documentVersion(doc *artifact.Document) int {
	n, err := strconv.Atoi(documentField(doc, "version"))
	if err != nil {
		return 0
	}
	return n
}

// brokenPhasePages builds the pages of a task that has an unreadable artifact.
func brokenPhasePages(dir string, docs artifact.Documents, fileErrs []*artifact.FileError) []PhasePage {
	byFile := map[string][]*artifact.FileError{}
	for _, fileErr := range fileErrs {
		byFile[fileErr.File] = append(byFile[fileErr.File], fileErr)
	}
	brokenFile := fileErrs[0].File
	pages := make([]PhasePage, 0, len(artifact.Phases()))
	for _, phase := range artifact.Phases() {
		path := filepath.Join(dir, phase.File())
		doc := docs[phase]
		page := PhasePage{
			Phase:   phase,
			Exists:  fileExists(path),
			Version: documentVersion(doc),
			Model:   documentField(doc, "model"),
			Path:    path,
			State:   string(phase),
			Outline: outline.Read(doc),
			Warning: fmt.Sprintf("pear cannot tell the state, because it cannot read %s.", brokenFile),
		}
		if errs := byFile[phase.File()]; len(errs) > 0 {
			var reasons []string
			for _, fileErr := range errs {
				if reason := brokenReason(fileErr.File, fileErr.Err); reason != "" {
					reasons = append(reasons, reason)
				}
			}
			page.Problem = strings.Join(reasons, ", ")
			if data, err := os.ReadFile(path); err == nil {
				page.Raw = string(data)
			}
		}
		pages = append(pages, page)
	}
	return pages
}

// fileExists reports whether path exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
