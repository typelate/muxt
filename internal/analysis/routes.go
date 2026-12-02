package analysis

import (
	"bytes"
	"go/token"
	"go/types"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/typelate/muxt/internal/muxt"
	"github.com/typelate/muxt/internal/source"
)

type DefinitionsConfiguration struct {
	Verbose            bool
	ReceiverPackage    string
	ReceiverType       string
	TemplatesVariables []string
}

// Function is a template function: Signature is its type as the text prints
// it, without the word func, and Type is that type.
type Function struct {
	Name      string
	Signature string
	Type      *types.Signature
}

// Definition is a route's template: String is its name as written.
type Definition struct {
	String string
}

// ReceiverMethod is a method of the receiver type: Signature is its type as
// the text prints it, without the word func, and Func is the method itself,
// which holds where it is declared.
type ReceiverMethod struct {
	Name      string
	Signature string
	Func      *types.Func
}

// Override is a name the templates variable's chain defined in more than one
// place, one of them in another package's files. Replaced and Kept are the
// define clause the set dropped and the one it kept; the text prints each as
// file:line:col.
type Override struct {
	Name     string
	Replaced token.Position
	Kept     token.Position
}

// Routes is the routes of one templates variable. Its --format json form is
// schema1.RouteSet, built by internal/output.
type Routes struct {
	// Variable is the templates variable the routes were found in.
	Variable        string
	Functions       []Function
	Definitions     []Definition
	Receiver        *types.Named
	ReceiverMethods []ReceiverMethod
	Overrides       []Override
}

func (result *Routes) WriteTo(w io.Writer) (int64, error) {
	var buf bytes.Buffer
	err := templates.ExecuteTemplate(&buf, "routes.txt.template", result)
	if err != nil {
		return 0, err
	}
	return io.Copy(w, &buf)
}

// NewRoutes lists each templates variable's route definitions and
// functions, and the receiver's methods when a receiver type was named. Files
// in the overrides are named by the absolute path the templates carry, so an
// editor can open them.
func NewRoutes(pkg source.Package, receiver *types.Named) ([]*Routes, error) {
	var results []*Routes

	for _, tv := range pkg.Variables {
		functions := tv.Funcs

		definitions, err := muxt.Definitions(tv)
		if err != nil {
			return nil, err
		}

		var funcList []Function
		for _, name := range slices.Sorted(maps.Keys(functions)) {
			s := strings.TrimPrefix(functions[name].String(), "func")
			funcList = append(funcList, Function{Name: name, Signature: s, Type: functions[name]})
		}

		var defList []Definition
		for _, def := range definitions {
			t := def.Template()
			if t == nil || t.Tree == nil || t.Tree.Root == nil {
				continue
			}
			defList = append(defList, Definition{String: def.String()})
		}

		result := Routes{
			Variable:    tv.Name,
			Functions:   funcList,
			Definitions: defList,
		}
		for _, o := range tv.Overrides {
			result.Overrides = append(result.Overrides, Override{
				Name:     o.Name,
				Replaced: o.Replaced.Position,
				Kept:     o.Kept.Position,
			})
		}

		if receiver != nil {
			result.Receiver = receiver
			for i := 0; i < receiver.NumMethods(); i++ {
				m := receiver.Method(i)
				result.ReceiverMethods = append(result.ReceiverMethods, ReceiverMethod{
					Name:      m.Name(),
					Signature: strings.TrimPrefix(m.Signature().String(), "func"),
					Func:      m,
				})
			}
		}
		results = append(results, &result)
	}

	return results, nil
}
