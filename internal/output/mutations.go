package output

import (
	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/mutation"
	"github.com/typelate/muxt/internal/source"
)

// Mutations is what muxt test-template-mutations prints with --format json.
//
// The text names files relative to the directory the command ran in; the JSON
// names them by absolute path, so every file in it is a place a tool can open.
func Mutations(m Meta, r *mutation.Report) schema0.Mutations {
	out := schema0.Mutations{
		Schema:                schema0.Version,
		MuxtVersion:           m.MuxtVersion,
		Baseline:              schema0.Baseline{Passed: r.Baseline.Passed, Seconds: r.Baseline.Seconds},
		DryRun:                r.DryRun,
		Seed:                  r.Seed,
		Templates:             r.Templates,
		Complexity:            r.Complexity,
		Total:                 r.Total,
		Killed:                r.Killed,
		Flaky:                 r.Flaky,
		Missed:                r.Missed,
		Skipped:               r.Skipped,
		Groups:                make([]schema0.Group, len(r.Groups)),
		Trimmed:               make([]schema0.Trimmed, len(r.Trimmed)),
		Diff:                  r.Diff,
		DiffError:             r.DiffError,
		CoverageKnown:         r.CoverageKnown,
		IncludeUncoveredNodes: r.IncludeUncoveredNodes,
		Note:                  r.Note,
	}
	for i, group := range r.Groups {
		out.Groups[i] = mutationGroup(r.Package, group)
	}
	for i, trimmed := range r.Trimmed {
		out.Trimmed[i] = schema0.Trimmed{
			CallSite:    Position(trimmed.CallPosition),
			Template:    trimmed.Template,
			DataType:    NewType(r.Package, trimmed.Dot, mutation.DisplayQualifier),
			FirstSeenAt: Position(trimmed.FirstSeen),
		}
	}
	for _, u := range r.Unchanged {
		out.Unchanged = append(out.Unchanged, schema0.Unchanged{Template: u.Template, File: u.AbsoluteFile, DataType: NewType(r.Package, u.Dot, mutation.DisplayQualifier)})
	}
	for _, u := range r.Unreached {
		out.Unreached = append(out.Unreached, schema0.Unreached{
			Template: u.Template,
			File:     u.AbsoluteFile,
			Position: schema0.Position{File: u.AbsoluteFile, Line: u.Line, Column: u.Column, Offset: u.Offset},
			Operator: string(u.Operator),
			Mutated:  u.Mutated,
		})
	}
	return out
}

func mutationGroup(pkg source.Package, group mutation.Group) schema0.Group {
	out := schema0.Group{
		CallSite:  Position(group.CallPosition),
		Entry:     group.Entry,
		DataType:  NewType(pkg, group.Dot, mutation.DisplayQualifier),
		Templates: make([]schema0.TemplateReport, len(group.Templates)),
	}
	for i, t := range group.Templates {
		report := schema0.TemplateReport{
			Template:        t.Template,
			File:            t.AbsoluteFile,
			DataType:        NewType(pkg, t.Dot, mutation.DisplayQualifier),
			ViaTemplateCall: t.Via,
			Complexity:      t.Complexity,
			Results:         make([]schema0.Result, len(t.Results)),
		}
		for j, r := range t.Results {
			report.Results[j] = schema0.Result{
				Status:   string(r.Status),
				Operator: string(r.Operator),
				Position: schema0.Position{File: t.AbsoluteFile, Line: r.Line, Column: r.Column, Offset: r.Offset},
				Original: r.Original,
				Mutated:  r.Mutated,
				Reason:   r.Reason,
				Seconds:  r.Seconds,
			}
		}
		out.Templates[i] = report
	}
	return out
}
