package output

import (
	"go/types"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/source"
)

// Identifier is the identifier of obj and where it is declared. A builtin such
// as string or error, and a type parameter, have no declaration a reader could
// open, so they are their name alone. An object with no package has no package.
//
// A declaration in a package muxt type checked from source, the described
// package and the others loaded from source beside it, has the position
// go/types holds. go/types reads every other package from export data, whose
// importer makes positions up (a $GOROOT-relative file, column 1, an offset
// that counts lines), so the declaration is looked up in the package's Go
// files instead, and has no position when the files do not declare it.
func Identifier(pkg source.Package, obj types.Object) schema0.Identifier {
	id := schema0.Identifier{Name: obj.Name()}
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
	if pkg.Parsed(obj.Pkg()) {
		if obj.Pos().IsValid() {
			pos := Position(pkg.Fset.Position(obj.Pos()))
			id.Position = &pos
		}
		return id
	}
	if at, ok := declaredPosition(pkg, obj); ok {
		pos := Position(at)
		id.Position = &pos
	}
	return id
}

// templatesVariable is the package-level variable of pkg called name, which
// holds the templates of a set, with where it is declared. A name the package
// scope does not hold is its name and package alone.
func templatesVariable(pkg source.Package, name string) schema0.Identifier {
	if obj := pkg.Types.Scope().Lookup(name); obj != nil {
		return Identifier(pkg, obj)
	}
	return schema0.Identifier{Name: name, Package: pkg.Types.Path()}
}
