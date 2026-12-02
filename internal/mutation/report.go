package mutation

import (
	"bufio"
	"fmt"
	"go/token"
	"go/types"
	"io"
	"strconv"

	"github.com/typelate/muxt/internal/source"
)

// Status is the verdict on one mutant.
type Status string

const (
	// StatusKilled means the tests failed while the mutation was in
	// place, which is the outcome to want: something asserts on the
	// behaviour the mutated action controls.
	StatusKilled Status = "KILL"

	// StatusMissed means the tests still passed, so nothing observes
	// what the action does.
	StatusMissed Status = "MISS"

	// StatusSkipped means the mutation was never run. It does not parse
	// or type check against the dot it would render with, so running it
	// would report a kill earned by a render error rather than by a test
	// observing a behaviour change; or it is a condition simplification
	// proved dead; or its action needs more combinations than
	// --max-cases allows. Result.Reason says which.
	StatusSkipped Status = "SKIP"

	// StatusFlaky means a test failed while the mutation was in place and
	// did not fail when run again alone, so the failure came from running
	// beside other mutants and not from the mutation. It is neither a kill
	// nor a miss: nothing is known about the mutant. Result.Reason names
	// the tests.
	StatusFlaky Status = "FLAKY"

	// StatusPending means the mutant was enumerated but not run, which
	// is every mutant in a dry run.
	StatusPending Status = "PEND"
)

// Result is one mutant and the verdict its test run produced.
type Result struct {
	Status   Status
	Operator Operator
	// Line and Column locate the action in its file, both one based, with
	// Column counting bytes; Offset is the zero based byte offset. The
	// file is its template's AbsoluteFile.
	Line     int
	Column   int
	Offset   int
	Original string
	Mutated  string

	// Reason says why a skipped mutant was not run.
	Reason string

	// Seconds is how long the mutant's test run took.
	Seconds float64

	// mutantIndex locates the mutant this result came from, so the run
	// does not have to carry the mutants inside the report it prints.
	mutantIndex int

	// overlay and failed are what a kill leaves for the run to repeat it
	// with: the overlay it ran against and the tests that failed.
	overlay string
	failed  []string
}

// label names the mutation: its operator, and for a combination or
// condition mutant the operands it substituted, which are the whole
// content of such a mutant. Without them the lines for one action would
// be identical.
func (r Result) label() string {
	if (r.Operator == OperatorOperands || r.Operator == OperatorCondition) && r.Mutated != "" {
		return string(r.Operator) + " " + r.Mutated
	}
	return string(r.Operator)
}

// TemplateReport gathers the mutants found in one template, rendered with
// one type of dot.
//
// File is relative to the directory the command ran in, which is what the
// text shows; AbsoluteFile is the same file as the JSON output names it.
type TemplateReport struct {
	Template     string
	File         string
	AbsoluteFile string
	DataType     string
	Dot          types.Type
	Via          bool
	Complexity   int
	Results      []Result
}

// Group gathers the templates reachable from one ExecuteTemplate call.
// CallSite is the call's position relative to the directory the command ran
// in, which is what the text shows; CallPosition is where it is, as the JSON
// output names it.
type Group struct {
	CallSite     string
	CallPosition token.Position
	Entry        string
	DataType     string
	Dot          types.Type
	Templates    []TemplateReport
}

// TrimmedTemplate is a subtree the traversal did not descend into because
// the same template had already been reached with the same type of dot.
// CallSite and FirstSeenAt are positions relative to the directory the command
// ran in, which is what the text shows; CallPosition and FirstSeen are where
// they are, as the JSON output names them.
type TrimmedTemplate struct {
	CallSite     string
	CallPosition token.Position
	Template     string
	DataType     string
	Dot          types.Type
	FirstSeenAt  string
	FirstSeen    token.Position
}

// UnchangedTemplate is a template a --diff run did not mutate: at the
// revision it read the same and was reached with the same type of dot.
// AbsoluteFile is File as the JSON output names it.
type UnchangedTemplate struct {
	Template     string
	File         string
	AbsoluteFile string
	DataType     string
	Dot          types.Type
}

// UnreachedMutant is a mutant no test reaches: the coverage pre-pass saw
// no test execute its action. It is skipped unless the run includes
// uncovered nodes, in which case it runs and is almost certainly missed;
// either way it is reported, to say why. Line, Column and Offset locate the
// action in its AbsoluteFile as a Result's do.
type UnreachedMutant struct {
	Template     string
	File         string
	AbsoluteFile string
	Line         int
	Column       int
	Offset       int
	Operator     Operator
	Mutated      string

	// mutantIndex locates the mutant in the plan, so it can be skipped.
	mutantIndex int
}

// BaselineResult records the unmutated run the mutants are compared
// against.
type BaselineResult struct {
	// Passed is whether the tests pass with no mutation in place. A
	// mutation run is only meaningful when they do.
	Passed bool

	// Seconds is how long the unmutated run took, which is what the
	// estimate for the whole run is built from.
	Seconds float64
}

// Report is the outcome of a whole mutation run. Its --format json form is
// schema0.Mutations, built by internal/output.
type Report struct {
	// Package is the package the report's types, Dot of each group and
	// template, belong to; the JSON output reads their declarations from it.
	Package source.Package

	Baseline   BaselineResult
	DryRun     bool
	Seed       uint64
	Verbose    bool
	Templates  int
	Complexity int
	Total      int
	Killed     int
	Flaky      int
	Missed     int
	Skipped    int
	Groups     []Group
	Trimmed    []TrimmedTemplate

	// Diff is the revision a --diff run compared with. DiffError says why
	// the templates there could not be read, in which case every template
	// counted as changed; otherwise Unchanged lists the ones left alone.
	Diff      string
	DiffError string
	Unchanged []UnchangedTemplate

	// CoverageKnown is whether the run knew which template blocks the
	// tests execute. Only then does Unreached list the mutants no test
	// reaches; without it nothing is known to be unreached. The summary
	// line counts them when there are any.
	CoverageKnown bool
	Unreached     []UnreachedMutant

	// IncludeUncoveredNodes is whether the unreached mutants were run.
	// Without it they were skipped, and count among Skipped.
	IncludeUncoveredNodes bool

	// Note says why a run narrowed by --template-pattern or --diff has
	// nothing to mutate, so an empty report is not read as one that
	// caught everything.
	Note string
}

// Err returns a MissedMutantsError when the run let a mutant through, and
// nil for a run that caught every mutant it ran and for a dry run.
//
// It is for after the report is written, the way go test fails once it
// has printed which tests failed, so the command alone can fail a CI job.
func (r *Report) Err() error {
	if r.DryRun || r.Missed == 0 {
		return nil
	}
	return &MissedMutantsError{Missed: r.Missed}
}

// eachTemplate iterates the report's templates in the order they were
// traversed, which is depth first from each call site.
func (r *Report) eachTemplate() func(func(*TemplateReport) bool) {
	return func(yield func(*TemplateReport) bool) {
		for i := range r.Groups {
			for j := range r.Groups[i].Templates {
				if !yield(&r.Groups[i].Templates[j]) {
					return
				}
			}
		}
	}
}

// tally counts the verdicts a run wrote into the report's results.
func (r *Report) tally() {
	for group := range r.eachTemplate() {
		for _, result := range group.Results {
			switch result.Status {
			case StatusKilled:
				r.Killed++
			case StatusFlaky:
				r.Flaky++
			case StatusMissed:
				r.Missed++
			}
		}
	}
}

// WriteTo renders the report as text.
//
// A preamble says how much work there is, so the run can be left alone or
// a CI timeout set from it. Then one block per ExecuteTemplate call, and
// within it one block per template, because a reader closing gaps works
// through a template at a time rather than a file at a time.
//
// Only misses are listed unless the report is verbose: a caught mutation
// is the expected outcome and says nothing that needs acting on.
func (r *Report) WriteTo(w io.Writer) (int64, error) {
	counter := &countingWriter{w: w}
	out := bufio.NewWriter(counter)

	r.writePreamble(out)

	for _, group := range r.Groups {
		blocks := r.templateBlocks(group)
		if len(blocks) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(out, "\n%s ExecuteTemplate %s (dot: %s)\n",
			group.CallSite, strconv.Quote(group.Entry), group.DataType)
		for _, block := range blocks {
			r.writeTemplate(out, block)
		}
	}

	r.writeTrimmed(out)
	r.writeUnchanged(out)
	r.writeUnreached(out)
	r.writeSummary(out)

	if err := out.Flush(); err != nil {
		return counter.n, err
	}
	return counter.n, nil
}

func (r *Report) writePreamble(out *bufio.Writer) {
	_, _ = fmt.Fprintf(out, "%d %s across %d %s (complexity %d, seed %d)\n",
		r.Total, pluralize(r.Total, "mutant"),
		r.Templates, pluralize(r.Templates, "template"),
		r.Complexity, r.Seed)
	r.writeDiff(out)
	if r.Note != "" {
		_, _ = fmt.Fprintln(out, r.Note)
	}

	switch {
	case r.DryRun:
		_, _ = fmt.Fprintln(out, "dry run: no tests were run")
	case r.Baseline.Passed:
		_, _ = fmt.Fprintln(out, "baseline ok")
	default:
		_, _ = fmt.Fprintln(out, "baseline failed")
	}
}

// templateBlocks returns the templates in a group that have something to
// report, which without verbose means the ones holding a miss.
func (r *Report) templateBlocks(group Group) []TemplateReport {
	var blocks []TemplateReport
	for _, template := range group.Templates {
		results := r.visibleResults(template)
		if len(results) == 0 {
			continue
		}
		template.Results = results
		blocks = append(blocks, template)
	}
	return blocks
}

func (r *Report) visibleResults(template TemplateReport) []Result {
	if r.Verbose || r.DryRun {
		// A dry run has no verdicts to filter by: listing what would
		// run is the whole point of it.
		return template.Results
	}
	var missed []Result
	for _, result := range template.Results {
		if result.Status == StatusMissed || result.Status == StatusFlaky {
			// A flaky kill is as much a thing to act on as a miss.
			missed = append(missed, result)
		}
	}
	return missed
}

func (r *Report) writeTemplate(out *bufio.Writer, template TemplateReport) {
	via := ""
	if template.Via {
		via = " via {{template}}"
	}
	count := ""
	if r.DryRun {
		// A dry run lists what would run, so say how much per template.
		count = fmt.Sprintf(", %d %s", len(template.Results), pluralize(len(template.Results), "mutant"))
	}
	_, _ = fmt.Fprintf(out, "  %s %s%s (complexity %d%s, dot: %s)\n",
		strconv.Quote(template.Template), template.File, via,
		template.Complexity, count, template.DataType)

	for _, result := range template.Results {
		line := fmt.Sprintf("    %s %d:%d %s",
			result.Status, result.Line, result.Column, result.label())
		if result.Reason != "" {
			line += " (" + result.Reason + ")"
		}
		_, _ = fmt.Fprintln(out, line)
	}
}

func (r *Report) writeTrimmed(out *bufio.Writer) {
	if !r.Verbose || len(r.Trimmed) == 0 {
		return
	}
	_, _ = fmt.Fprintf(out, "\ntrimmed %d %s already mutated with the same dot:\n",
		len(r.Trimmed), pluralize(len(r.Trimmed), "subtree"))
	for _, trimmed := range r.Trimmed {
		_, _ = fmt.Fprintf(out, "  %s at %s, first reached from %s\n",
			strconv.Quote(trimmed.Template), trimmed.CallSite, trimmed.FirstSeenAt)
	}
}

// writeDiff says what a --diff run compared with, and how much of the
// work that took away.
func (r *Report) writeDiff(out *bufio.Writer) {
	if r.Diff == "" {
		return
	}
	if r.DiffError != "" {
		_, _ = fmt.Fprintf(out, "every template counts as changed: the templates at %s could not be read (%s)\n", r.Diff, r.DiffError)
		return
	}
	_, _ = fmt.Fprintf(out, "%d %s unchanged since %s\n",
		len(r.Unchanged), pluralize(len(r.Unchanged), "template"), r.Diff)
}

func (r *Report) writeUnchanged(out *bufio.Writer) {
	if !r.Verbose || len(r.Unchanged) == 0 {
		return
	}
	_, _ = fmt.Fprintf(out, "\nunchanged since %s, not mutated:\n", r.Diff)
	for _, u := range r.Unchanged {
		_, _ = fmt.Fprintf(out, "  %s %s (dot: %s)\n", strconv.Quote(u.Template), u.File, u.DataType)
	}
}

func (r *Report) writeUnreached(out *bufio.Writer) {
	if !r.Verbose || len(r.Unreached) == 0 {
		return
	}
	_, _ = fmt.Fprintf(out, "\nno test reaches %d %s:\n",
		len(r.Unreached), pluralize(len(r.Unreached), "mutant"))
	for _, u := range r.Unreached {
		_, _ = fmt.Fprintf(out, "  %s %s %d:%d %s\n", strconv.Quote(u.Template), u.File,
			u.Line, u.Column, Result{Operator: u.Operator, Mutated: u.Mutated}.label())
	}
}

func (r *Report) writeSummary(out *bufio.Writer) {
	_, _ = fmt.Fprintln(out)
	unreached := ""
	if r.CoverageKnown && len(r.Unreached) > 0 {
		// Left out of a run in which the tests reach every mutant, so
		// the line reads as it always has, and of one whose coverage is
		// unknown, which the pre-pass already warned about.
		unreached = fmt.Sprintf(", %d unreached", len(r.Unreached))
		if r.IncludeUncoveredNodes {
			// Otherwise they are among the skips.
			unreached += " (run)"
		}
	}
	if r.DryRun {
		_, _ = fmt.Fprintf(out, "%d %s, %d runnable, %d skipped%s\n",
			r.Total, pluralize(r.Total, "mutant"), r.Total-r.Skipped, r.Skipped, unreached)
		return
	}
	flaky := ""
	if r.Flaky > 0 {
		// Left out of a run that had none, so the line reads as it
		// always has unless --workers produced a failure to explain.
		flaky = fmt.Sprintf(", %d flaky", r.Flaky)
	}
	_, _ = fmt.Fprintf(out, "%d %s, %d killed%s, %d missed, %d skipped%s\n",
		r.Total, pluralize(r.Total, "mutant"), r.Killed, flaky, r.Missed, r.Skipped, unreached)
}

func pluralize(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// countingWriter counts the bytes written through it so WriteTo can
// report a total without buffering the whole report.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
