package output

import (
	"github.com/typelate/muxt/internal/mutation"
	"github.com/typelate/muxt/internal/source"
	"github.com/typelate/muxt/output/schema1"
)

// Mutations is what muxt test-template-mutations prints with --format json.
//
// The text names files relative to the directory the command ran in; the JSON
// names them by absolute path, so every file in it is a place a tool can open.
func Mutations(m Meta, r *mutation.Report) schema1.Mutations {
	out := schema1.Mutations{
		Schema:                schema1.Version,
		MuxtVersion:           m.MuxtVersion,
		Baseline:              schema1.Baseline{Passed: r.Baseline.Passed, Seconds: r.Baseline.Seconds},
		DryRun:                r.DryRun,
		Seed:                  r.Seed,
		Templates:             r.Templates,
		Complexity:            r.Complexity,
		Total:                 r.Total,
		Killed:                r.Killed,
		Flaky:                 r.Flaky,
		Missed:                r.Missed,
		Skipped:               r.Skipped,
		Groups:                make([]schema1.Group, len(r.Groups)),
		Trimmed:               make([]schema1.Trimmed, len(r.Trimmed)),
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
		out.Trimmed[i] = schema1.Trimmed{
			CallSite:    Position(trimmed.CallPosition),
			Template:    trimmed.Template,
			DataType:    NewType(r.Package, trimmed.Dot, mutation.DisplayQualifier),
			FirstSeenAt: Position(trimmed.FirstSeen),
		}
	}
	for _, u := range r.Unchanged {
		out.Unchanged = append(out.Unchanged, schema1.Unchanged{Template: u.Template, File: u.AbsoluteFile, DataType: NewType(r.Package, u.Dot, mutation.DisplayQualifier)})
	}
	for _, u := range r.Unreached {
		out.Unreached = append(out.Unreached, schema1.Unreached{
			Template: u.Template,
			File:     u.AbsoluteFile,
			Position: schema1.Position{File: u.AbsoluteFile, Line: u.Line, Column: u.Column, Offset: u.Offset},
			Operator: string(u.Operator),
			Mutated:  u.Mutated,
		})
	}
	return out
}

func mutationGroup(pkg source.Package, group mutation.Group) schema1.Group {
	out := schema1.Group{
		CallSite:  Position(group.CallPosition),
		Entry:     group.Entry,
		DataType:  NewType(pkg, group.Dot, mutation.DisplayQualifier),
		Templates: make([]schema1.TemplateReport, len(group.Templates)),
	}
	for i, t := range group.Templates {
		report := schema1.TemplateReport{
			Template:        t.Template,
			File:            t.AbsoluteFile,
			DataType:        NewType(pkg, t.Dot, mutation.DisplayQualifier),
			ViaTemplateCall: t.Via,
			Complexity:      t.Complexity,
			Results:         make([]schema1.Result, len(t.Results)),
		}
		for j, r := range t.Results {
			report.Results[j] = schema1.Result{
				Status:   string(r.Status),
				Operator: string(r.Operator),
				Position: schema1.Position{File: t.AbsoluteFile, Line: r.Line, Column: r.Column, Offset: r.Offset},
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
