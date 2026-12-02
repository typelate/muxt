package output

import (
	"go/types"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/source"
)

// ReferenceSet is the references of one templates variable of one package run,
// which is one set of a listing's output.
type ReferenceSet struct {
	// Key and Entry name the muxt.json entry the run read, and are empty
	// for a run that read none.
	Key, Entry string
	// Dir is the package's directory as the run selected it.
	Dir string
	// Package is the package the variable is declared in.
	Package source.Package
	// Variable is the templates variable's name.
	Variable string
	// TemplateDataType is the name of the set's template data type, which
	// is what a reference's receiver and result are read from.
	TemplateDataType string
	Templates        []analysis.NamedReferences
}

// TemplateCalls is what muxt list-template-calls prints with --format json.
func TemplateCalls(m Meta, sets []ReferenceSet) schema0.TemplateCalls {
	out := schema0.TemplateCalls{Schema: schema0.Version, MuxtVersion: m.MuxtVersion, Sets: make([]schema0.TemplateSet, len(sets))}
	for i, set := range sets {
		out.Sets[i] = templateSet(set)
	}
	return out
}

// TemplateCallers is what muxt list-template-callers prints with --format json.
func TemplateCallers(m Meta, sets []ReferenceSet) schema0.TemplateCallers {
	return schema0.TemplateCallers(TemplateCalls(m, sets))
}

func templateSet(set ReferenceSet) schema0.TemplateSet {
	path := set.Package.Types.Path()
	templates := make([]schema0.TemplateReferences, len(set.Templates))
	for i, named := range set.Templates {
		references := make([]schema0.TemplateReference, len(named.References))
		for j, ref := range named.References {
			references[j] = templateReference(set.Package, named.Formatter.Qualifier, set.TemplateDataType, ref)
		}
		templates[i] = schema0.TemplateReferences{Name: named.Name, References: references}
	}
	return schema0.TemplateSet{
		Key:               set.Key,
		Entry:             set.Entry,
		Package:           schema0.Package{Path: path, Dir: set.Dir},
		TemplatesVariable: templatesVariable(set.Package, set.Variable),
		Templates:         templates,
	}
}

// templateReference writes the types with q, the qualifier that wrote
// ref.Data, so the text of the data is the text the text listing prints.
func templateReference(pkg source.Package, q types.Qualifier, dataType string, ref analysis.TemplateReference) schema0.TemplateReference {
	out := schema0.TemplateReference{
		Name:     ref.Name,
		Kind:     ref.Kind.String(),
		Position: Position(ref.Position),
	}
	// A reference that could not be located in its file is its start alone.
	if ref.Span.IsValid() {
		out.Position = Span(ref.Span.Position, ref.Span.End)
	}
	if ref.NameSpan.IsValid() {
		name := Span(ref.NameSpan.Position, ref.NameSpan.End)
		out.NamePosition = &name
	}
	// A call in code the type checker skipped has no data type.
	if ref.DataType != nil {
		data := NewType(pkg, ref.DataType, q)
		out.Data = &data
		out.Receiver, out.Result = TemplateData(pkg, ref.DataType, dataType, q)
	}
	return out
}
