package output

import (
	"go/types"

	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/source"
	"github.com/typelate/muxt/output/schema1"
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
func TemplateCalls(m Meta, sets []ReferenceSet) schema1.TemplateCalls {
	out := schema1.TemplateCalls{Schema: schema1.Version, MuxtVersion: m.MuxtVersion, Sets: make([]schema1.TemplateSet, len(sets))}
	for i, set := range sets {
		out.Sets[i] = templateSet(set)
	}
	return out
}

// TemplateCallers is what muxt list-template-callers prints with --format json.
func TemplateCallers(m Meta, sets []ReferenceSet) schema1.TemplateCallers {
	return schema1.TemplateCallers(TemplateCalls(m, sets))
}

func templateSet(set ReferenceSet) schema1.TemplateSet {
	path := set.Package.Types.Path()
	templates := make([]schema1.TemplateReferences, len(set.Templates))
	for i, named := range set.Templates {
		references := make([]schema1.TemplateReference, len(named.References))
		for j, ref := range named.References {
			references[j] = templateReference(set.Package, named.Formatter.Qualifier, set.TemplateDataType, ref)
		}
		templates[i] = schema1.TemplateReferences{Name: named.Name, References: references}
	}
	return schema1.TemplateSet{
		Key:               set.Key,
		Entry:             set.Entry,
		Package:           schema1.Package{Path: path, Dir: set.Dir},
		TemplatesVariable: schema1.Identifier{Name: set.Variable, Package: path},
		Templates:         templates,
	}
}

// templateReference writes the types with q, the qualifier that wrote
// ref.Data, so the text of the data is the text the text listing prints.
func templateReference(pkg source.Package, q types.Qualifier, dataType string, ref analysis.TemplateReference) schema1.TemplateReference {
	out := schema1.TemplateReference{
		Name:     ref.Name,
		Kind:     ref.Kind.String(),
		Position: Position(ref.Position),
	}
	// A call in code the type checker skipped has no data type.
	if ref.DataType != nil {
		data := NewType(pkg, ref.DataType, q)
		out.Data = &data
		out.Receiver, out.Result = TemplateData(pkg, ref.DataType, dataType, q)
	}
	return out
}
