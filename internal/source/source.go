// Package source holds a Go package as muxt reads it: its types, and each
// templates variable it declares with where its templates were written and
// where they are executed.
//
// It holds nothing about the standard library. What route resolution needs
// to know about that is asked of a muxt.Checker.
//
// internal/load builds a Package from a go/packages load; that is the only
// step that runs the go command. Everything muxt does after it -- route
// resolution, generation, type checking templates, planning mutations --
// reads a Package. It is plain data, with no function fields and no loader
// behind it, so a test can write one as a literal or build one from source
// type checked in memory.
package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/typelate/htt"
	html "github.com/typelate/htt/template"
)

// Package is a loaded Go package.
type Package struct {
	// Fset positions every object in Types and every position in the
	// variables.
	Fset *token.FileSet

	// Types is the package: the one declaring the templates variables,
	// whose package-scope functions a template name may call.
	Types *types.Package

	// Files are the package's parsed Go files, which hold the bodies of
	// methods a template calls, such as ones added to the generated
	// TemplateData type. It is empty for a Package built without syntax.
	Files []*ast.File

	// FromSource are the other packages that were type checked from their
	// source in the same load, whose objects have the positions of their
	// declarations. Types is always one of them.
	FromSource []*types.Package

	// GoFiles are the absolute names of the Go files that make up each
	// package of the loaded graph, by import path: the described package, the
	// ones type checked from source beside it, and the ones go/types read from
	// export data. It is how a declaration is found in a package whose objects
	// have no real position. A package the load did not reach has no entry.
	GoFiles map[string][]string

	// Declared holds, by import path, where each package-level declaration
	// and method is written in GoFiles, keyed by name and by "Type.Method". A
	// reader fills an entry the first time it asks about a package, so that
	// each package's files are parsed once per run. It may be nil, and then
	// nothing is kept.
	Declared map[string]map[string]token.Position

	// Variables are the templates variables that were asked for, in the
	// order they were named.
	Variables []Variable
}

// Parsed reports whether pkg was type checked from source, so that the
// position of an object it declares is where the object is written. A package
// go/types read from export data is not: its importer makes positions up (a
// $GOROOT-relative file, column 1, an offset that counts lines).
func (p Package) Parsed(pkg *types.Package) bool {
	return pkg != nil && (pkg == p.Types || slices.Contains(p.FromSource, pkg))
}

// Variable is one package-level templates variable.
type Variable struct {
	// Name is the variable's name.
	Name string

	// Set is the template set the variable holds. A text/template
	// variable is carried as an html/template value with the same trees:
	// muxt reads names and trees and never executes the set.
	Set *html.Template

	// Text reports that the variable holds a text/template set, whose
	// templates parse as text rather than HTML.
	Text bool

	// Functions are the functions a template in the set may call: the
	// builtins and those registered with Funcs.
	Functions map[string]*types.Signature

	// Funcs are only the functions registered with Funcs calls in the
	// variable's construction chain.
	Funcs map[string]*types.Signature

	// FuncPositions are where the names in the FuncMap keys that registered
	// Funcs begin, inside the keys' quotes, by function name. A function a Funcs call registered has
	// one; a builtin has none.
	FuncPositions map[string]token.Position

	// Definitions locate where each template in the set was written, by
	// template name. A template whose source is unknown has none.
	Definitions map[string]Definition

	// Overrides are the names the construction chain defined in more than
	// one place, one of them in another package's files, in parse order.
	// The set keeps one definition of a name, so the other is recorded here
	// or nowhere.
	Overrides []Override

	// Calls are the variable's ExecuteTemplate calls with a string
	// literal template name, in file order.
	Calls []Call

	// NonLiteralCalls are where the variable's other ExecuteTemplate calls
	// are written, in file order: those whose template name is not a
	// string literal, as in a render helper taking the name as a
	// parameter. Which template such a call renders is not known until
	// run time, so it cannot be type checked.
	NonLiteralCalls []token.Position
}

// NamePosition reports where a template's name begins in the source that
// defines it: the first byte inside the name's quotes.
func (v Variable) NamePosition(templateName string) (token.Position, bool) {
	definition, ok := v.Definitions[templateName]
	if !ok || !definition.NameSpan.IsValid() {
		return token.Position{}, false
	}
	return definition.NameSpan.Position, true
}

// Definition locates the text defining one template.
type Definition struct {
	// Name is the template's name.
	Name string

	// Define spans the define or block clause, End the clause that closes
	// it, and TemplateName the quoted name in the define clause. For a
	// template with no define clause -- the one a parsed text itself
	// carries -- TemplateName and End are unset and Define spans the text.
	Define, End, TemplateName Span

	// NameSpan is the name inside the quotes of TemplateName, as the bytes
	// of the file hold it: the quotes of a name in an interpreted Go string
	// may take two bytes each. It is unset where TemplateName is.
	NameSpan Span

	// Tree is the template's parse tree.
	Tree *htt.Tree

	// Text locates the offsets of Tree's nodes, which count bytes of the
	// text the tree was parsed from, in the file that holds the text.
	Text TextMap

	// Package is the import path of the package whose embed.FS the
	// template's file came from, empty for the package that declares the
	// variable. A {{define}} inherits the file's package.
	Package string
}

// Shared reports whether the template was defined in another package's
// files. It is what a consumer asks to leave a template alone that the
// analyzed package does not own.
func (d Definition) Shared() bool { return d.Package != "" }

// Site is where one definition of an overridden name was written.
type Site struct {
	// Package is the import path of the package whose files held the
	// definition, as Definition.Package.
	Package string

	// Position is the definition's define clause.
	Position token.Position
}

// Override records a name defined twice across the chain where one
// definition came from another package's files. Both are recorded because
// the template set keeps only one of them.
type Override struct {
	Name string

	// Replaced is the definition the set dropped, Kept the one it kept.
	Replaced, Kept Site
}

// Span is a run of bytes in a file.
type Span struct {
	token.Position
	Length int

	// End is the position of the byte after the run, so a clause written on
	// several lines ends on its last line.
	End token.Position
}

// TextMap resolves byte offsets in template text to positions in the file the
// text was read from.
//
// Template text read from a template file corresponds to that file byte for
// byte. Template text written as a Go string literal does not: it begins
// partway into the file and its escape sequences are wider in the source than
// in the value, so offsets there are translated. The zero TextMap locates
// nothing.
type TextMap struct {
	// File is the file holding the text, as the fileset that read it knows it.
	File *token.File

	// Base is the offset of the template text within File.
	Base int

	// Offsets maps each byte offset in the template text to its offset
	// within the file, relative to Base. It is nil when the text and the
	// file correspond byte for byte.
	Offsets []int
}

// Span resolves the text from offset start to offset end, the offset of the
// byte after the last. A range that cannot be located is the zero Span, which
// is not valid.
func (m TextMap) Span(start, end int) Span {
	first, ok := m.offset(start)
	if !ok {
		return Span{}
	}
	last, ok := m.offset(end)
	if !ok {
		return Span{}
	}
	return Span{
		Position: m.File.Position(m.File.Pos(first)),
		Length:   last - first,
		End:      m.File.Position(m.File.Pos(last)),
	}
}

// offset translates a byte offset in the template text to one in the file. The
// offset one past the end of the text is valid, so that a range can address the
// end of a template.
func (m TextMap) offset(text int) (int, bool) {
	switch {
	case m.File == nil, text < 0:
		return 0, false
	case m.Offsets == nil:
		if text > m.File.Size() {
			return 0, false
		}
		return m.Base + text, true
	case text >= len(m.Offsets):
		return 0, false
	default:
		return m.Base + m.Offsets[text], true
	}
}

// Call is one templatesVariable.ExecuteTemplate(w, name, data) call.
type Call struct {
	// Position is where the call is written.
	Position token.Position

	// End is the position of the byte after the call's closing parenthesis.
	End token.Position

	// Name spans the template name inside the quotes of its string literal.
	// It is not valid when the name is not written as one.
	Name Span

	// Template is the template name the call passes.
	Template string

	// Data is the type of the data argument, the type of dot the
	// template is executed with.
	Data types.Type
}
