package output

import (
	"go/types"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/source"
)

// TemplateData is the receiver and the result types of t when t is the
// template data type named name, possibly behind one pointer, instantiated
// with a receiver and a result, as in *TemplateData[RoutesReceiver, int64].
// For any other type both are nil, so a template given a type of the program's
// own has neither. pkg is the package the output describes.
func TemplateData(pkg source.Package, t types.Type, name string, q types.Qualifier) (receiver, result *schema0.Type) {
	if pointer, ok := t.(*types.Pointer); ok {
		t = pointer.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Name() != name || named.TypeArgs().Len() != 2 {
		return nil, nil
	}
	r := NewType(pkg, named.TypeArgs().At(0), q)
	v := NewType(pkg, named.TypeArgs().At(1), q)
	return &r, &v
}
