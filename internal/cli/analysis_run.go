package cli

import (
	"fmt"
	"io"
	"log"

	"github.com/spf13/cobra"

	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/load"
	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/internal/source"
)

// namedFailure is err for a keyed run, naming the job it came from. A caller that wraps must also turn cobra's own error line back on if a
// diagnostic silenced it, or the run ends with no word of whose failure it was.
func namedFailure(job setRun, keyed bool, err error) error {
	if !keyed {
		return err
	}
	return fmt.Errorf("%s: %w", job.Name(), err)
}

// keyedWriter writes key and a newline ahead of the first thing written to w,
// so a job that reports nothing prints nothing, and one that reports
// something says whose it is.
type keyedWriter struct {
	w       io.Writer
	key     string
	written bool
}

func (k *keyedWriter) Write(p []byte) (int, error) {
	if !k.written {
		k.written = true
		if _, err := io.WriteString(k.w, k.key+"\n"); err != nil {
			return 0, err
		}
	}
	return k.w.Write(p)
}

// checkRunner checks the sets of runs from one load, a package after the
// packages it imports, and stops at the first one that fails.
func checkRunner(loadPackages packageLoader) func(*cobra.Command, []packageRun, analysis.CheckConfiguration) error {
	return func(cmd *cobra.Command, runs []packageRun, config analysis.CheckConfiguration) error {
		return runJobs(cmd, loadPackages, runs, jobVisitor{
			Visit: func(_ int, job setRun, l *load.Loaded, keyed bool) (bool, error) {
				// In a keyed run the diagnostics of a job say which it is.
				var diagnostics io.Writer = cmd.ErrOrStderr()
				if keyed {
					diagnostics = &keyedWriter{w: diagnostics, key: job.Name()}
				}
				logger := log.New(diagnostics, "", 0)
				pkg, err := l.Package(job.Dir, job.Config.TemplatesVariables)
				if err != nil {
					err = checkFailure(cmd, err)
					if keyed {
						cmd.SilenceErrors = false
					}
					return false, namedFailure(job, keyed, err)
				}
				result, err := analysis.Check(config, logger, pkg)
				if err != nil {
					// Check logged each diagnostic; its error is only their count, and
					// cobra repeating it after them would bury the last diagnostic.
					// In a keyed run the line carries the job's key, so it stays on.
					cmd.SilenceErrors = !keyed
					return false, namedFailure(job, keyed, err)
				}
				summary := plural(result.Checked, "template")
				if result.NonLiteral > 0 {
					summary += ", " + plural(result.NonLiteral, "call site") + " skipped"
				}
				if keyed {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), job.Name())
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "ok: %s\n", summary)
				return false, nil
			},
		})
	}
}

// listing is what a listing command makes of one set's package: the text of
// the whole package, and the references of each templates variable, which
// --format json prints as a set apiece.
type listing struct {
	text      io.WriterTo
	variables []analysis.VariableReferences
}

// callersRunner lists the template callers of runs from one load. version
// is the muxt version a JSON output states.
func callersRunner(loadPackages packageLoader, version func() (string, bool)) func(*cobra.Command, []packageRun, analysis.TemplateCallersConfiguration) error {
	return func(cmd *cobra.Command, runs []packageRun, config analysis.TemplateCallersConfiguration) error {
		list := func(pkg source.Package) (listing, error) {
			result, err := analysis.NewTemplateCallers(config, pkg)
			if err != nil {
				return listing{}, err
			}
			return listing{text: result, variables: result.Variables}, nil
		}
		encode := func(m output.Meta, sets []output.ReferenceSet) any {
			callers := output.TemplateCallers(m, sets)
			return &callers
		}
		return runListing(cmd, loadPackages, runs, metaFor(version), list, encode)
	}
}

// callsRunner lists the template calls of runs from one load. version is the
// muxt version a JSON output states.
func callsRunner(loadPackages packageLoader, version func() (string, bool)) func(*cobra.Command, []packageRun, analysis.TemplateCallsConfiguration) error {
	return func(cmd *cobra.Command, runs []packageRun, config analysis.TemplateCallsConfiguration) error {
		list := func(pkg source.Package) (listing, error) {
			result, err := analysis.NewTemplateCalls(config, pkg)
			if err != nil {
				return listing{}, err
			}
			return listing{text: result, variables: result.Variables}, nil
		}
		encode := func(m output.Meta, sets []output.ReferenceSet) any {
			calls := output.TemplateCalls(m, sets)
			return &calls
		}
		return runListing(cmd, loadPackages, runs, metaFor(version), list, encode)
	}
}

// runListing writes what list makes of each set's package. In a keyed run each
// text listing is headed by its set's name. With --format json the run is one
// object: every templates variable of every set is a set of it, written once
// every package has been listed, so a run that fails writes nothing.
func runListing(cmd *cobra.Command, loadPackages packageLoader, runs []packageRun, meta output.Meta, list func(pkg source.Package) (listing, error), encode func(output.Meta, []output.ReferenceSet) any) error {
	sets, err := newJSONSets[output.ReferenceSet](cmd)
	if err != nil {
		return err
	}
	err = runJobs(cmd, loadPackages, runs, jobVisitor{
		Visit: func(_ int, job setRun, l *load.Loaded, keyed bool) (bool, error) {
			pkg, err := l.Package(job.Dir, job.Config.TemplatesVariables)
			if err != nil {
				if keyed {
					cmd.SilenceErrors = false
				}
				return false, namedFailure(job, keyed, err)
			}
			listed, err := list(pkg)
			if err != nil {
				if keyed {
					cmd.SilenceErrors = false
				}
				return false, namedFailure(job, keyed, err)
			}
			if sets.collect(func() []output.ReferenceSet {
				var collected []output.ReferenceSet
				for _, variable := range listed.variables {
					set := output.ReferenceSet{Dir: job.Dir, Package: pkg, Variable: variable.Name, TemplateDataType: job.Config.TemplateDataType, Templates: variable.Templates}
					if keyed {
						set.Key, set.Entry = job.Key, job.Where()
					}
					collected = append(collected, set)
				}
				return collected
			}) {
				return false, nil
			}
			text := listed.text
			if keyed {
				text = keyedText{key: job.Name(), result: text}
			}
			return false, writeText(cmd, cmd.OutOrStdout(), text)
		},
	})
	if err != nil {
		return err
	}
	return sets.write(cmd, func(sets []output.ReferenceSet) any { return encode(meta, sets) })
}

// keyedText is a listing's text, headed by its set's name in a keyed run.
type keyedText struct {
	key    string
	result io.WriterTo
}

func (k keyedText) WriteTo(w io.Writer) (int64, error) {
	return writeKeyed(w, k.key, k.result)
}

// writeKeyed writes key on a line of its own, when there is one, then result.
func writeKeyed(w io.Writer, key string, result io.WriterTo) (int64, error) {
	var n int64
	if key != "" {
		written, err := fmt.Fprintln(w, key)
		n += int64(written)
		if err != nil {
			return n, err
		}
	}
	written, err := result.WriteTo(w)
	return n + written, err
}
