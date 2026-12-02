package analysis

import (
	"bytes"
	"go/types"
	"io"
	"regexp"

	"github.com/typelate/htt"

	"github.com/typelate/muxt/internal/check"

	"github.com/typelate/muxt/internal/source"
)

type TemplateCallsConfiguration struct {
	// TemplatesVariables are listed in order.
	TemplatesVariables []string

	// FilterTemplates, when set, limits the listing to templates whose
	// name matches one of them.
	FilterTemplates []*regexp.Regexp
}

// TemplateCalls is what the templates of each templates variable call. It
// keeps the variables apart, so a set is the references of one variable; the
// text lists every variable's templates in one list, as Templates returns them.
type TemplateCalls struct {
	Variables []VariableReferences
}

// Templates is every variable's templates, in the order of the variables.
func (result *TemplateCalls) Templates() []NamedReferences {
	return flattenReferences(result.Variables)
}

func (result *TemplateCalls) WriteTo(w io.Writer) (int64, error) {
	var buf bytes.Buffer
	err := templates.ExecuteTemplate(&buf, "template_calls.txt.template", result)
	if err != nil {
		return 0, err
	}
	return io.Copy(w, &buf)
}

// NewTemplateCalls shows what templates use (other templates they call)
func NewTemplateCalls(config TemplateCallsConfiguration, pkg source.Package) (*TemplateCalls, error) {
	combined := &TemplateCalls{}
	for _, lt := range pkg.Variables {
		combined.Variables = append(combined.Variables, VariableReferences{Name: lt.Name, Templates: templateCalls(config, pkg, lt)})
	}
	return combined, nil
}

func templateCalls(config TemplateCallsConfiguration, pkg source.Package, lt source.Variable) []NamedReferences {
	global := newGlobal(pkg, lt)
	refs := make(map[string][]TemplateReference)

	global.InspectTemplateNode = func(node *htt.TemplateNode, tree *htt.Tree, data types.Type, _ check.Definition) {
		span, name := actionSpans(lt, tree, node)
		refs[tree.Name] = append(refs[tree.Name], TemplateReference{
			Name:     node.Name,
			Kind:     ParseTemplateNode,
			Position: check.ParseNodePosition(tree, node),
			Span:     span,
			NameSpan: name,
			DataType: data,
		})
	}

	for _, c := range lt.Calls {
		executeTemplateTree(global, lt.Set, c.Template, c.Data)
	}

	return newReferences(pkg.Types.Path(), refs, config.FilterTemplates)
}
