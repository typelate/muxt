package load

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"iter"

	"golang.org/x/tools/go/packages"

	"github.com/typelate/muxt/internal/source"
)

// Package reads the package at dir among pl, with the templates variables
// named, in order, into a source.Package. It is where a go/packages result
// stops: past it, a run holds go/types values and template sets and
// nothing that needs the go command.
//
// It fails when no loaded package is at dir, or at the first variable that
// does not evaluate to a template set.
func Package(dir string, pl []*packages.Package, variables []string) (source.Package, error) {
	pkg, ok := packageInDirectory(pl, dir)
	if !ok {
		return source.Package{}, NoPackageError(dir, pl)
	}
	result := source.Package{
		Fset:  pkg.Fset,
		Types: pkg.Types,
		Files: pkg.Syntax,
	}
	for _, loaded := range pl {
		// A package with no module is the standard library, loaded from
		// source only because it is asked for beside the package; muxt
		// reads it as the standard library, not as the user's code.
		if loaded.Types != nil && len(loaded.Syntax) > 0 && loaded.Module != nil {
			result.FromSource = append(result.FromSource, loaded.Types)
		}
	}
	result.GoFiles = goFiles(pl)
	result.Declared = make(map[string]map[string]token.Position)
	imports, err := embedPackages(pkg)
	if err != nil {
		return source.Package{}, err
	}
	for _, name := range variables {
		variable, err := readVariable(pkg, name, imports)
		if err != nil {
			return source.Package{}, err
		}
		result.Variables = append(result.Variables, variable)
	}
	return result, nil
}

// goFiles lists the Go files of every package reachable from pl through
// imports, by import path. The go command reports them for dependencies too,
// so reading them costs no type checking.
func goFiles(pl []*packages.Package) map[string][]string {
	files := make(map[string][]string)
	var visit func(p *packages.Package)
	visit = func(p *packages.Package) {
		if _, seen := files[p.PkgPath]; seen {
			return
		}
		files[p.PkgPath] = p.GoFiles
		for _, imported := range p.Imports {
			visit(imported)
		}
	}
	for _, p := range pl {
		visit(p)
	}
	return files
}

// readVariable evaluates the templates variable name in pkg: its template set,
// the functions its templates may call, where each template was defined,
// and the ExecuteTemplate calls made on it.
func readVariable(pkg *packages.Package, name string, imports map[string]source.EmbedPackage) (source.Variable, error) {
	lt, ts, err := htmlTemplates(name, pkg, imports)
	if err != nil {
		return source.Variable{}, err
	}
	variable := source.Variable{
		Name:          name,
		Set:           ts,
		Text:          isText(lt),
		Functions:     lt.Functions(),
		Funcs:         lt.CollectedFunctions(),
		FuncPositions: lt.FuncPositions(),
		Definitions:   make(map[string]source.Definition),
		Overrides:     lt.Overrides(),
	}
	for _, t := range ts.Templates() {
		d, ok := lt.FindDefinition(t.Name())
		if !ok {
			continue
		}
		variable.Definitions[t.Name()] = source.Definition{
			Name:         d.Name,
			Define:       source.Span{Position: d.Define.Position, Length: d.Define.Length, End: d.Define.End},
			End:          source.Span{Position: d.End.Position, Length: d.End.Length, End: d.End.End},
			TemplateName: source.Span{Position: d.TemplateName.Position, Length: d.TemplateName.Length, End: d.TemplateName.End},
			NameSpan:     source.Span{Position: d.NameSpan.Position, Length: d.NameSpan.Length, End: d.NameSpan.End},
			Tree:         d.Tree,
			Text:         d.Text(),
			Package:      d.Package,
		}
	}
	literal := make(map[*ast.CallExpr]bool)
	for call := range lt.ExecuteTemplateCalls() {
		literal[call.Call] = true
		variable.Calls = append(variable.Calls, source.Call{
			Position: pkg.Fset.Position(call.Call.Pos()),
			End:      pkg.Fset.Position(call.Call.End()),
			Name:     nameInQuotes(pkg.Fset, call.Call),
			Template: call.TemplateName,
			Data:     call.DataType,
		})
	}
	for call := range executeTemplateCalls(pkg, pkg.Types.Scope().Lookup(name)) {
		if !literal[call] {
			variable.NonLiteralCalls = append(variable.NonLiteralCalls, pkg.Fset.Position(call.Pos()))
		}
	}
	return variable, nil
}

// nameInQuotes spans the template name inside the quotes of the string literal
// that is the second argument of an ExecuteTemplate call. It is the zero Span
// when the name is written some other way.
func nameInQuotes(fset *token.FileSet, call *ast.CallExpr) source.Span {
	if len(call.Args) != 3 {
		return source.Span{}
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING || len(lit.Value) < 2 {
		return source.Span{}
	}
	start, end := fset.Position(lit.Pos()+1), fset.Position(lit.End()-1)
	return source.Span{Position: start, Length: end.Offset - start.Offset, End: end}
}

// executeTemplateCalls yields every variable.ExecuteTemplate(w, name, data)
// call in pkg, whatever its template name argument is.
func executeTemplateCalls(pkg *packages.Package, variable types.Object) iter.Seq[*ast.CallExpr] {
	return func(yield func(*ast.CallExpr) bool) {
		if variable == nil || pkg.TypesInfo == nil {
			return
		}
		for _, file := range pkg.Syntax {
			keepWalking := true
			ast.Inspect(file, func(node ast.Node) bool {
				if !keepWalking {
					return false
				}
				call, ok := node.(*ast.CallExpr)
				if !ok || len(call.Args) != 3 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "ExecuteTemplate" {
					return true
				}
				receiver, ok := sel.X.(*ast.Ident)
				if !ok || pkg.TypesInfo.Uses[receiver] != variable {
					return true
				}
				keepWalking = yield(call)
				return keepWalking
			})
			if !keepWalking {
				return
			}
		}
	}
}

// ReceiverName names the type a route calls: Type, declared in the package
// with import path Package, or in the package being read when Package is empty.
type ReceiverName struct {
	Package string
	Type    string
}

// Receiver finds the receiver type named by name in the package at dir among
// pl, or in the package with import path name.Package when it is set.
func Receiver(dir string, pl []*packages.Package, name ReceiverName) (*types.Named, error) {
	pkg, ok := packageInDirectory(pl, dir)
	if !ok {
		return nil, NoPackageError(dir, pl)
	}
	return findType(pl, cmp.Or(name.Package, pkg.PkgPath), name.Type)
}

// CheckLoaded returns the error Package would for dir when pl holds no package
// there, so a run can refuse before it writes anything what would stop that
// directory's job anyway. A package that loaded with type errors is present
// and passes: generate runs before a package compiles.
func CheckLoaded(dir string, pl []*packages.Package) error {
	if _, ok := packageInDirectory(pl, dir); !ok {
		return NoPackageError(dir, pl)
	}
	return nil
}
