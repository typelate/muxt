package output

import (
	"go/types"

	"github.com/typelate/muxt/internal/source"
	"github.com/typelate/muxt/output/schema1"
)

// Identifier is the identifier of obj and where it is declared. A builtin such
// as string or error, and a type parameter, have no declaration a reader could
// open, so they are their name alone. Every other member is left out when
// go/types does not know it: an object with no package has no package, and one
// with no valid position has no position.
//
// pkg is the package the output describes, the one muxt parsed. Only its
// declarations have a position: go/types reads every other package from
// export data, whose importer makes positions up (a $GOROOT-relative file,
// column 1, an offset that counts lines).
func Identifier(pkg source.Package, obj types.Object) schema1.Identifier {
	id := schema1.Identifier{Name: obj.Name()}
	if tn, ok := obj.(*types.TypeName); ok {
		if _, isParam := types.Unalias(tn.Type()).(*types.TypeParam); isParam {
			return id
		}
	}
	if declaring := obj.Pkg(); declaring != nil {
		id.Package = declaring.Path()
	} else {
		return id
	}
	if obj.Pkg() == pkg.Types && obj.Pos().IsValid() {
		pos := Position(pkg.Fset.Position(obj.Pos()))
		id.Position = &pos
	}
	return id
}
