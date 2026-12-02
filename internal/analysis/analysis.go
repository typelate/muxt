package analysis

import (
	"cmp"
	"embed"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/typelate/muxt/internal/astgen"
	"github.com/typelate/muxt/internal/source"
)

//go:embed *.txt.template
var outputTemplates embed.FS

var templates = template.Must(template.New("output").Funcs(template.FuncMap{
	"repeat":        strings.Repeat,
	"filepathBase":  filepath.Base,
	"indent":        indent,
	"formatImports": func(im *astgen.TypeFormatter) string { return strings.TrimSpace(astgen.Format(im.GenDecl())) },
}).ParseFS(outputTemplates, "*"))

func matchesAny(value string, filters []*regexp.Regexp) bool {
	for _, filter := range filters {
		if filter.MatchString(value) {
			return true
		}
	}
	return false
}

func indent(prefix, in string) string {
	lines := strings.Split(in, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

type TemplateReferenceKind int

const (
	ParseTemplateNode TemplateReferenceKind = 1 + iota
	ExecuteTemplateNode
)

func (k TemplateReferenceKind) String() string {
	switch k {
	case ParseTemplateNode:
		return "template"
	case ExecuteTemplateNode:
		return "execute_template"
	default:
		return "<unknown template reference kind>"
	}
}

// TemplateReference is one place a template is named: a {{template}} action
// or an ExecuteTemplate call. Data is the type the template is given as the
// text prints it, empty when the checker did not reach the reference.
// DataType is that type, nil in the same case.
type TemplateReference struct {
	Name     string
	Kind     TemplateReferenceKind
	Position token.Position
	// Span is the whole action or call and NameSpan the name of the template
	// it calls inside its quotes, in the file that holds them. Either is not
	// valid when the reference cannot be located, and NameSpan when the name is
	// not a string literal. Position, which the text listing prints, is where
	// the reference starts.
	Span, NameSpan source.Span
	DataType       types.Type
	Data           string
}

// NamedReferences is the references of one template, with the imports its
// data types need in the text.
type NamedReferences struct {
	Name string
	// Imports is Formatter when the data types need an import, and nil
	// otherwise: the text prints the imports only then.
	Imports *astgen.TypeFormatter
	// Formatter named the packages in each reference's Data. A type written
	// with its Qualifier has the names Data has.
	Formatter  *astgen.TypeFormatter
	References []TemplateReference
}

// VariableReferences is the references of one templates variable.
type VariableReferences struct {
	// Name is the templates variable's name.
	Name      string
	Templates []NamedReferences
}

func flattenReferences(variables []VariableReferences) []NamedReferences {
	var all []NamedReferences
	for _, v := range variables {
		all = append(all, v.Templates...)
	}
	return all
}

// newReferences lists refs by name in order, keeping the names that match one
// of filter, or all of them when filter is empty.
func newReferences(pkgPath string, refs map[string][]TemplateReference, filter []*regexp.Regexp) []NamedReferences {
	var named []NamedReferences
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		if len(filter) > 0 && !matchesAny(name, filter) {
			continue
		}
		named = append(named, NewNamedReferences(pkgPath, name, refs[name]))
	}
	return named
}

func NewNamedReferences(pkgPath, name string, refs []TemplateReference) NamedReferences {
	im := astgen.NewTypeFormatter(pkgPath)
	for i, ref := range refs {
		// A call in code the type checker skipped has no data type.
		if ref.DataType != nil {
			refs[i].Data = types.TypeString(ref.DataType, im.Qualifier)
		}
	}

	slices.SortFunc(refs, func(a, b TemplateReference) int {
		c := strings.Compare(a.Name, b.Name)
		if c != 0 {
			return c
		}
		c = cmp.Compare(a.Position.Filename, b.Position.Filename)
		if c != 0 {
			return c
		}
		c = cmp.Compare(a.Position.Offset, b.Position.Offset)
		if c != 0 {
			return c
		}
		c = strings.Compare(a.Kind.String(), b.Kind.String())
		if c != 0 {
			return c
		}
		return strings.Compare(a.Data, b.Data)
	})
	refs = slices.CompactFunc(refs, func(a, b TemplateReference) bool {
		return a.Kind == b.Kind && a.Name == b.Name && a.Position == b.Position && a.Data == b.Data
	})

	nr := NamedReferences{
		Name:       name,
		Formatter:  im,
		References: refs,
	}
	if len(im.Imports) != 0 {
		nr.Imports = im
	}
	return nr
}
