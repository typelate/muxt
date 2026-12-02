package output

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"

	"github.com/typelate/muxt/internal/source"
)

// declaredPosition is where obj is declared, found in the Go files of its
// package: the first byte of the declared name. It is for an object whose
// package go/types read from export data, so that its own position is made up.
//
// A package-level type, func, var or const is found by its name, and a method
// by its receiver type's name and its own. Nothing else is: not a field, not a
// local, and not a name the package's files do not declare. A package whose
// files are unknown has no declarations.
func declaredPosition(pkg source.Package, obj types.Object) (token.Position, bool) {
	declaring := obj.Pkg()
	if declaring == nil {
		return token.Position{}, false
	}
	key, ok := declarationKey(obj)
	if !ok {
		return token.Position{}, false
	}
	path := declaring.Path()
	found, ok := pkg.Declared[path]
	if !ok {
		files, known := pkg.GoFiles[path]
		if !known {
			return token.Position{}, false
		}
		found = declarationsIn(files)
		// A Package built without the map has nowhere to keep the answer, and
		// parses again for the next object.
		if pkg.Declared != nil {
			pkg.Declared[path] = found
		}
	}
	at, ok := found[key]
	return at, ok
}

// declarationKey is how a package's declarations are indexed: the name of a
// package-level object, and "Type.Method" for a method.
func declarationKey(obj types.Object) (string, bool) {
	switch obj := obj.(type) {
	case *types.Var:
		if obj.IsField() {
			return "", false
		}
	case *types.Func:
		if recv := obj.Signature().Recv(); recv != nil {
			t := recv.Type()
			if p, ok := types.Unalias(t).(*types.Pointer); ok {
				t = p.Elem()
			}
			named, ok := t.(interface{ Obj() *types.TypeName })
			if !ok {
				return "", false
			}
			return named.Obj().Name() + "." + obj.Name(), true
		}
	}
	return obj.Name(), true
}

// declarationsIn parses the files and indexes what they declare by the key
// declarationKey gives. A file that cannot be read or parsed declares nothing,
// so one broken file does not hide the others.
func declarationsIn(files []string) map[string]token.Position {
	fset := token.NewFileSet()
	found := make(map[string]token.Position)
	add := func(key string, name *ast.Ident) {
		if name.Name == "_" {
			return
		}
		if _, dup := found[key]; !dup {
			found[key] = fset.Position(name.Pos())
		}
	}
	for _, name := range files {
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil {
					if decl.Name.Name != "init" {
						add(decl.Name.Name, decl.Name)
					}
				} else if len(decl.Recv.List) == 1 {
					if recv := receiverTypeName(decl.Recv.List[0].Type); recv != "" {
						add(recv+"."+decl.Name.Name, decl.Name)
					}
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						add(spec.Name.Name, spec.Name)
						if iface, ok := spec.Type.(*ast.InterfaceType); ok {
							for _, m := range iface.Methods.List {
								for _, n := range m.Names {
									add(spec.Name.Name+"."+n.Name, n)
								}
							}
						}
					case *ast.ValueSpec:
						for _, n := range spec.Names {
							add(n.Name, n)
						}
					}
				}
			}
		}
	}
	return found
}

// receiverTypeName is the name of the type a method is declared on, with the
// pointer and the type parameters of the receiver written around it removed.
func receiverTypeName(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}
