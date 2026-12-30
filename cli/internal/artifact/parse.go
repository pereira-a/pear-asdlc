package artifact

// parseIngest validates the fields of ingest.md.
func parseIngest(f *fields) (*Ingest, []error) {
	f.identity()
	p := &Ingest{}
	p.Version, _ = f.integer("version", 1, true)
	p.Source, _ = f.text("source", false)
	status, _ := f.enum("status", []string{"draft", "complete"}, true)
	p.Status = Status(status)
	if status == string(StatusDraft) {
		return p, f.errs
	}
	gate, _ := f.enum("gate", []string{"pass", "block"}, true)
	p.Gate = Gate(gate)
	p.BlockingQuestions, _ = f.integer("blocking_questions", 0, true)
	return p, f.errs
}

// parseResearch validates the fields of research.md.
func parseResearch(f *fields) (*Research, []error) {
	f.identity()
	p := &Research{}
	p.Version, _ = f.integer("version", 1, true)
	p.BasedOnIngest, _ = f.integer("based_on_ingest_version", 1, true)
	status, _ := f.enum("status", []string{"draft", "complete"}, true)
	p.Status = Status(status)
	if status == string(StatusDraft) {
		return p, f.errs
	}
	gate, _ := f.enum("gate", []string{"pass", "block"}, true)
	p.Gate = Gate(gate)
	p.BlockingQuestions, _ = f.integer("blocking_questions", 0, true)
	p.ContradictedAssumptions, _ = f.integer("contradicted_assumptions", 0, true)
	return p, f.errs
}

// parsePlan validates the fields of plan.md.
func parsePlan(f *fields) (*Plan, []error) {
	f.identity()
	p := &Plan{}
	p.Version, _ = f.integer("version", 1, true)
	p.BasedOnIngest, _ = f.integer("based_on_ingest_version", 1, true)
	p.BasedOnResearch, _ = f.integer("based_on_research_version", 1, true)
	status, _ := f.enum("status", []string{"draft", "complete"}, true)
	p.Status = Status(status)
	if status == string(StatusDraft) {
		return p, f.errs
	}
	review, _ := f.enum("review", []string{"pending", "approved"}, true)
	p.Review = Review(review)
	p.DecisionsForReview, _ = f.integer("decisions_for_review", 0, true)
	return p, f.errs
}

// parseImplement validates the fields of implement.md.
func parseImplement(f *fields) (*Implement, []error) {
	f.identity()
	p := &Implement{}
	p.Version, _ = f.integer("version", 1, true)
	p.BasedOnPlan, _ = f.integer("based_on_plan_version", 1, true)
	status, _ := f.enum("status", []string{"in_progress", "complete", "failed"}, true)
	p.Status = Status(status)
	gate, _ := f.enum("gate", []string{"pass", "fail", "not_run"}, true)
	p.Gate = Gate(gate)
	p.Branch, _ = f.text("branch", true)
	base, ok := f.text("base_commit", true)
	if ok && !isCommit(base) {
		f.errf("field %q: invalid value %q, want 7 to 64 lowercase hexadecimal characters", "base_commit", base)
	}
	p.BaseCommit = base
	p.Commits = f.commits("commits")
	p.StepsTotal, _ = f.integer("steps_total", 0, true)
	p.StepsDone, _ = f.integer("steps_done", 0, true)
	return p, f.errs
}

// parseVerify validates the fields of verify.md.
func parseVerify(f *fields) (*Verify, []error) {
	f.identity()
	p := &Verify{}
	p.Version, _ = f.integer("version", 1, true)
	p.BasedOnPlan, _ = f.integer("based_on_plan_version", 1, true)
	p.BasedOnImplement, _ = f.integer("based_on_implement_version", 1, true)
	status, _ := f.enum("status", []string{"draft", "complete"}, true)
	p.Status = Status(status)
	if status == string(StatusDraft) {
		return p, f.errs
	}
	verdict, _ := f.enum("verdict", []string{"GO", "NO_GO", "SKIPPED"}, true)
	p.Verdict = Verdict(verdict)
	switch p.Verdict {
	case VerdictNoGo:
		returnsTo, _ := f.enum("returns_to", []string{"ingest", "plan", "implement"}, true)
		p.ReturnsTo = Phase(returnsTo)
		p.Blockers, _ = f.integer("blockers", 0, true)
		p.NoGoCount, _ = f.integer("no_go_count", 1, true)
	case VerdictGo:
		f.mustBeEmpty("returns_to", verdict)
		p.Blockers, _ = f.integer("blockers", 0, false)
		commit, ok := f.text("verified_commit", true)
		if ok && !isCommit(commit) {
			f.errf("field %q: invalid value %q, want 7 to 64 lowercase hexadecimal characters", "verified_commit", commit)
		}
		p.VerifiedCommit = commit
	case VerdictSkipped:
		f.mustBeEmpty("returns_to", verdict)
		_, _ = f.enum("skipped_by", []string{"user"}, true)
	}
	return p, f.errs
}

// parsePR validates the fields of pr.md.
func parsePR(f *fields) (*PR, []error) {
	f.identity()
	p := &PR{}
	p.Version, _ = f.integer("version", 1, true)
	p.BasedOnVerify, _ = f.integer("based_on_verify_version", 1, true)
	status, _ := f.enum("status", []string{"prepared", "complete", "failed"}, true)
	p.Status = Status(status)
	_, hasHead := f.value("head_commit")
	if status != string(StatusPrepared) && !hasHead {
		switch status {
		case string(StatusComplete):
			p.URL, _ = f.text("pr_url", true)
		case string(StatusFailed):
			p.Failure, _ = f.text("failure", false)
		}
		return p, f.errs
	}
	review, _ := f.enum("review", []string{"pending", "approved"}, true)
	p.Review = Review(review)
	p.Approval, _ = f.text("approval", false)
	commit, ok := f.text("head_commit", true)
	if ok {
		if len(commit) < 40 || !isCommit(commit) {
			f.errf("field %q: invalid value %q, want 40 to 64 lowercase hexadecimal characters", "head_commit", commit)
		} else {
			p.HeadCommit = commit
		}
	}
	p.Base, _ = f.text("base", true)
	p.Head, _ = f.text("head", true)
	if p.Base != "" && p.Head != "" && p.Base == p.Head {
		f.errf("field %q: value %q is equal to base, want a different branch", "head", p.Head)
	}
	state, _ := f.enum("state", []string{"draft", "ready"}, true)
	p.State = state
	if status == string(StatusComplete) {
		p.URL, _ = f.text("pr_url", true)
	}
	p.Failure, _ = f.text("failure", false)
	p.Labels = f.list("labels")
	p.Reviewers = f.list("reviewers")
	title, err := prTitle(f.data)
	if err != nil {
		f.errf("section %q: %s", "Title", err.Error())
	} else {
		p.Title = title
	}
	description, ok := prDescriptionSection(f.data)
	if !ok {
		f.errf("section %q: missing", "Description")
	} else if description == "" {
		f.errf("section %q: empty text", "Description")
	} else {
		p.Description = description
	}
	p.Digest = prDigest(p)
	return p, f.errs
}

// mustBeEmpty records a problem when the field has a value.
func (f *fields) mustBeEmpty(name, context string) {
	if v, ok := f.value(name); ok {
		f.errf("field %q: value %q, want empty for %s", name, v, context)
	}
}

// isCommit reports whether s is 7 to 64 lowercase hexadecimal characters.
func isCommit(s string) bool {
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
