package check

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"strconv"
	"unicode/utf8"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	muxtsource "github.com/typelate/muxt/internal/source"
)

// Ported from upstream typelate/check v0.8.3 definition.go (eda3f3e..0f33449).
// Upstream locates define clauses with its own internal/lex text scanner
// and recovers per-definition trees and block pipelines by reparsing with
// text/template/parse. Here the clauses come from muxt's own template
// lexer (defineClauses) and the trees and pipelines from muxt's parser,
// which keeps DefineNode and BlockNode inline with their source offsets.

// Span is a byte range in a source file.
//
// The embedded Position follows go/token semantics: Line and Column are
// both one based and Column counts bytes from the start of the line.
type Span struct {
	token.Position

	// Length is the range's size in bytes, measured in the file named by
	// Position.
	Length int

	// End is the position of the byte after the range, which is on a later
	// line than Position when the range crosses a newline.
	End token.Position
}

// String renders the span as file:line:column+length, or "-" when the
// span locates nothing.
func (s Span) String() string {
	if !s.IsValid() {
		return "-"
	}
	return s.Position.String() + "+" + strconv.Itoa(s.Length)
}

// Definition locates where a template was defined.
//
// A zero Definition reports an unknown location: its spans are invalid,
// which is what an inspector receives for a template that was never
// defined.
type Definition struct {
	// Name is the defined template's name.
	Name string

	// Define spans the {{define "x"}} or {{block "x" .}} clause, from the
	// left delimiter through the right delimiter, trim markers included.
	Define Span

	// End spans the matching {{end}} clause.
	End Span

	// TemplateName spans the quoted name literal inside Define, quotes
	// included. It is invalid for a template that has no define clause.
	TemplateName Span

	// NameSpan spans the name inside the quotes of TemplateName. It is
	// invalid for a template that has no define clause.
	NameSpan Span

	// Tree is the defined template's parse tree, the same one the
	// checker walks, saving a caller a second lookup. It is nil in a
	// zero Definition, and for a definition the template set does not
	// know it is a reparse of the source the definition was written in.
	Tree *htt.Tree

	// Package is the import path of the package whose files the
	// definition was read from, empty for the analyzed package.
	Package string

	// blockPipeline is the pipeline a block clause passes to the
	// template it defines, and is nil for every other definition. A
	// block clause cannot be written without one, so its presence is
	// what tells a block from a define.
	blockPipeline *htt.PipeNode
}

// IsBlock reports whether a block clause defined this template, rather
// than a define clause.
func (d Definition) IsBlock() bool { return d.blockPipeline != nil }

// BlockPipeline returns the pipeline the block clause passes to the
// template it defines, or nil when the template was not defined by a
// block clause.
func (d Definition) BlockPipeline() *htt.PipeNode { return d.blockPipeline }

// definitionSet resolves a template name to the definition that survived
// being defined more than once.
type definitionSet map[string]Definition

// newDefinitionSet collapses definitions, in the order they were parsed,
// to the one that each name resolves to at run time.
func newDefinitionSet(ordered []Definition) definitionSet {
	set := make(definitionSet, len(ordered))
	for _, def := range ordered {
		if prev, ok := set[def.Name]; ok && !displaces(prev, def) {
			continue
		}
		set[def.Name] = def
	}
	return set
}

// overridesIn reports, once per name and in the order each name was first
// overridden, the names a definition in another package's files took part
// in replacing. It applies the rule newDefinitionSet does, so Kept is the
// definition the set holds at the end of the chain: a definition with an
// empty body leaves the earlier one in place and replaces nothing. A chain
// in which every displacement is between the analyzed package's own files is
// not an override: the package wrote them all.
//
// Replaced is the last dropped definition from a package other than Kept's,
// because that is the one a reader expected to render and did not: for
// shared, own, own it is the shared file, and for own, shared it is the own
// file. When every dropped definition is in Kept's package, as with two
// files of one shared package, it is the one Kept displaced.
//
// A shared definition that ends the chain after the analyzed package's own
// definition of the name was dropped is an error, *SharedReplacesOwnError:
// the template a reader sees in the package's own file must be the one that
// renders. The first such name in the order it was first overridden is
// reported.
func overridesIn(ordered []Definition) ([]muxtsource.Override, error) {
	type chain struct {
		held       Definition
		dropped    []Definition
		overridden bool
	}
	chains := make(map[string]*chain, len(ordered))
	var names []string
	for _, def := range ordered {
		c, ok := chains[def.Name]
		if !ok {
			chains[def.Name] = &chain{held: def}
			continue
		}
		if !displaces(c.held, def) {
			continue
		}
		crossesPackages := c.held.Package != "" || def.Package != ""
		if crossesPackages && !c.overridden {
			c.overridden = true
			names = append(names, def.Name)
		}
		c.dropped = append(c.dropped, c.held)
		c.held = def
	}
	overrides := make([]muxtsource.Override, 0, len(names))
	for _, name := range names {
		c := chains[name]
		if c.held.Package != "" {
			for i := len(c.dropped) - 1; i >= 0; i-- {
				if c.dropped[i].Package == "" {
					return nil, &SharedReplacesOwnError{
						Name:   name,
						Own:    muxtsource.Site{Position: c.dropped[i].Define.Position},
						Shared: muxtsource.Site{Package: c.held.Package, Position: c.held.Define.Position},
					}
				}
			}
		}
		replaced := c.dropped[len(c.dropped)-1]
		for i := len(c.dropped) - 1; i >= 0; i-- {
			if c.dropped[i].Package != c.held.Package {
				replaced = c.dropped[i]
				break
			}
		}
		overrides = append(overrides, muxtsource.Override{
			Name:     name,
			Replaced: muxtsource.Site{Package: replaced.Package, Position: replaced.Define.Position},
			Kept:     muxtsource.Site{Package: c.held.Package, Position: c.held.Define.Position},
		})
	}
	return overrides, nil
}

// SharedReplacesOwnError reports a template of the analyzed package's own
// files that a shared file, parsed after it, replaces. html/template lets a
// later definition win, so the template a reader sees in the package's own
// file would not be the one that renders.
type SharedReplacesOwnError struct {
	// Name is the template's name.
	Name string

	// Own is the package's own definition that is replaced, Shared the
	// definition in another package's file that replaces it.
	Own, Shared muxtsource.Site
}

// Error leads with the package's own definition, the file its author edits,
// then names the fix: parse the shared files first so the package's own win.
func (e *SharedReplacesOwnError) Error() string {
	return fmt.Sprintf("%s: template %q is replaced by %s; parse the shared embed.FS before this package's own files",
		e.Own.Position, e.Name, e.Shared.Position)
}

func (s definitionSet) FindDefinition(name string) (Definition, bool) {
	def, ok := s[name]
	return def, ok
}

// adoptTrees replaces each definition's tree with the one trees holds for
// that name.
//
// Definitions are built from a reparse of the source each was written
// in, which is what makes it possible to tell which of several
// definitions of a name survived. Those trees are not the ones the
// checker walks, though. Once the surviving definition is known, it
// takes the executed tree, so that following Definition.Tree and reading
// Definition.Define agree about which file the template came from.
//
// A name the template set does not know keeps the tree it was built
// with, since nothing better is available.
func (s definitionSet) adoptTrees(trees TreeFinder) {
	for name, def := range s {
		tree, ok := trees.FindTree(name)
		if !ok {
			continue
		}
		def.Tree = tree
		s[name] = def
	}
}

// displaces reports whether next replaces prev, following the rule the
// template set applies when it associates a parse tree: a definition
// whose body is empty leaves an existing body in place.
func displaces(prev, next Definition) bool {
	if prev.Tree == nil || next.Tree == nil {
		return true
	}
	return !htt.IsEmptyTree(next.Tree.Root)
}

// definitionsIn returns a Definition for every template that a template
// file defines, with positions resolved against filename.
//
// options are the lexer options the text was parsed with.
func definitionsIn(rootName, filename, text string, options lex.Options) []Definition {
	return definitions(source{file: textFile(filename, text)}, rootName, text, options)
}

// definitionsInLiteral returns a Definition for every template that a Go
// string literal defines, with positions resolved to the Go file holding
// the literal so that they address real bytes in that file.
func definitionsInLiteral(fset *token.FileSet, lit *ast.BasicLit, rootName string, options lex.Options) []Definition {
	text, err := strconv.Unquote(lit.Value)
	if err != nil {
		return nil
	}
	file := fset.File(lit.Pos())
	if file == nil {
		return nil
	}
	literal, ok := literalSource(file, lit)
	if !ok {
		return nil
	}
	offsets := literalOffsets(literal)
	if offsets == nil {
		return nil
	}
	src := source{file: file, base: file.Offset(lit.Pos()), offsets: offsets}
	return definitions(src, rootName, text, options)
}

// literalSource returns the literal as it is written in the file.
//
// go/scanner drops the carriage returns from a raw string literal, so its
// value is shorter than the bytes it was read from, while positions keep
// addressing the file. Mapping a value offset back onto a real byte
// therefore has to walk the file's own bytes. Only a literal whose two
// lengths disagree needs them, so the ordinary file is never re-read.
func literalSource(file *token.File, lit *ast.BasicLit) (string, bool) {
	start, end := file.Offset(lit.Pos()), file.Offset(lit.End())
	if end-start == len(lit.Value) {
		return lit.Value, true
	}
	b, err := os.ReadFile(file.Name())
	if err != nil || start < 0 || end > len(b) {
		return "", false
	}
	literal := string(b[start:end])
	// The file may have changed since it was parsed, in which case these
	// offsets address something else entirely.
	if len(literal) == 0 || len(lit.Value) == 0 || literal[0] != lit.Value[0] {
		return "", false
	}
	return literal, true
}

// definitions locates every template text defines.
//
// The first result is always rootName, the template that owns text
// itself. It has no define clause, so it spans the whole of text: Define
// is empty at the start and End is empty at the end. Definitions written
// with a define or block clause follow in source order.
func definitions(src source, rootName, text string, options lex.Options) []Definition {
	root, parsed := parseTrees(rootName, text, options)
	defs := []Definition{{
		Name:   rootName,
		Define: src.span(textSpan{Off: 0}),
		End:    src.span(textSpan{Off: len(text)}),
		Tree:   root,
	}}
	for _, c := range defineClauses(text, options.LeftDelim, options.RightDelim) {
		p := parsed[c.Define.Off]
		defs = append(defs, Definition{
			Name:          c.Name,
			Define:        src.span(c.Define),
			End:           src.span(c.End),
			TemplateName:  src.span(c.NameLiteral),
			NameSpan:      nameSpan(src, c.NameLiteral),
			Tree:          p.tree,
			blockPipeline: p.pipeline,
		})
	}
	return defs
}

// nameSpan is the range inside the quotes of a name literal. The quotes are
// one byte each in the template text, which is not the width they have in
// the file when the text is an interpreted Go string and they are escaped.
func nameSpan(src source, literal textSpan) Span {
	if !literal.IsValid() || literal.Len < 2 {
		return Span{}
	}
	return src.span(textSpan{Off: literal.Off + 1, Len: literal.Len - 2})
}

// parsedDefinition is what the parser contributes to one definition: the
// tree its body becomes and, for a block clause, the pipeline it passes.
type parsedDefinition struct {
	tree     *htt.Tree
	pipeline *htt.PipeNode
}

// parseTrees reparses text to recover each defined template's own parse
// tree, which is the tree that definition would contribute if it won.
// Taking the trees from the finished template instead would hand every
// definition of a name the one that survived, leaving no way to tell
// which of them that was.
//
// The parser keeps define and block clauses inline as DefineNode and
// BlockNode, each starting at its clause's left delimiter, so the result
// is keyed by that offset: the same offset defineClauses reports as the
// start of Define. A text that does not parse yields no trees.
//
// options are the ones the text was parsed with when the set was built
// (Template.ParseOptions, with the call's delimiters), so the text parses
// here as it did there: as text for a text/template set, and with break
// and continue keywords only where the set allowed them.
func parseTrees(rootName, text string, options lex.Options) (*htt.Tree, map[int]parsedDefinition) {
	treeSet := make(map[string]*htt.Tree)
	root, err := htt.ParseTree(rootName, rootName, text, treeSet, options)
	if err != nil {
		return nil, nil
	}
	// Extract builds a tree for each top-level define and block; a block
	// nested in another definition's body is only registered in treeSet.
	// Both share the clause's body list, which pairs a tree back up with
	// its node.
	byBody := make(map[*htt.ListNode]*htt.Tree)
	for _, tree := range htt.Extract(root) {
		byBody[tree.Root] = tree
	}
	for _, tree := range treeSet {
		byBody[tree.Root] = tree
	}
	parsed := make(map[int]parsedDefinition)
	htt.Walk(root, func(_ *htt.Tree, n htt.Node) {
		switch n := n.(type) {
		case *htt.DefineNode:
			parsed[int(n.Start())] = parsedDefinition{tree: byBody[n.Body]}
		case *htt.BlockNode:
			parsed[int(n.Start())] = parsedDefinition{tree: byBody[n.Body], pipeline: n.Pipe}
		}
	})
	return root, parsed
}

// textSpan is a byte range within template text, relative to the start
// of the text it was scanned from. An Off below zero marks an absent
// range. It stands in for upstream's internal/lex Span, which muxt's
// lexer has no counterpart for: lex.Token carries Pos and End instead.
type textSpan struct {
	Off int
	Len int
}

// IsValid reports whether the span locates anything.
func (s textSpan) IsValid() bool { return s.Off >= 0 }

// invalidSpan marks a range that could not be located.
var invalidSpan = textSpan{Off: -1}

// defineClause locates one template definition: the clause that opens
// it, the quoted name inside that clause, and the clause that closes it.
type defineClause struct {
	// Name is the defined template's name.
	Name string
	// Define spans the {{define ...}} or {{block ...}} clause, from the
	// left delimiter through the right delimiter, trim markers included.
	Define textSpan
	// NameLiteral spans the quoted name literal inside Define, quotes
	// included.
	NameLiteral textSpan
	// End spans the matching {{end}} clause.
	End textSpan
}

// defineClauses locates every define and block clause in text along with
// the {{end}} clause that closes it, in source order.
//
// It walks the template lexer's tokens rather than searching the text,
// so quoted arguments that contain delimiters and comments that contain
// whole decoy clauses are read the way the parser reads them. Lexing
// does not need the text to parse, so a definition left open by
// malformed input is still found, with an invalid End. Scanning stops at
// the first lexical error.
//
// Empty delimiters select the template defaults.
func defineClauses(text, leftDelim, rightDelim string) []defineClause {
	scanner := lex.New(text, lex.Options{
		LeftDelim:  cmp.Or(leftDelim, "{{"),
		RightDelim: cmp.Or(rightDelim, "}}"),
		BreakOK:    true,
		ContinueOK: true,
	})

	var (
		defs []defineClause
		// open holds an index into defs for each enclosing define or
		// block clause, and -1 for any other clause that {{end}} closes.
		open []int

		// The action being read: where its left delimiter starts, its
		// leading keyword, and the name literal of a define or block.
		start       lex.Pos
		keyword     lex.TokenType
		wantKeyword bool
		wantName    bool
		name        string
		nameLit     textSpan
	)
	for {
		tok := scanner.Next()
		switch tok.Type {
		case lex.TokenTypeEOF, lex.TokenTypeError:
			return defs
		case lex.TokenTypeLeftDelim:
			start, keyword, wantKeyword, wantName = tok.Pos, 0, true, false
			name, nameLit = "", invalidSpan
		case lex.TokenTypeSpace:
		case lex.TokenTypeRightDelim:
			span := textSpan{Off: int(start), Len: int(tok.End - start)}
			switch keyword {
			case lex.TokenTypeDefine, lex.TokenTypeBlock:
				defs = append(defs, defineClause{Name: name, Define: span, NameLiteral: nameLit, End: invalidSpan})
				open = append(open, len(defs)-1)
			case lex.TokenTypeIf, lex.TokenTypeRange, lex.TokenTypeWith:
				open = append(open, -1)
			case lex.TokenTypeEnd:
				if len(open) == 0 {
					continue
				}
				if i := open[len(open)-1]; i >= 0 {
					defs[i].End = span
				}
				open = open[:len(open)-1]
			}
			wantKeyword, wantName = false, false
		default:
			switch {
			case wantKeyword:
				keyword, wantKeyword = tok.Type, false
				wantName = keyword == lex.TokenTypeDefine || keyword == lex.TokenTypeBlock
			case wantName:
				wantName = false
				if tok.Type != lex.TokenTypeString && tok.Type != lex.TokenTypeRawString {
					continue
				}
				unquoted, err := strconv.Unquote(tok.Value)
				if err != nil {
					continue
				}
				name, nameLit = unquoted, textSpan{Off: int(tok.Pos), Len: int(tok.End - tok.Pos)}
			}
		}
	}
}

// source resolves byte offsets in template text to positions in the file
// the text was read from.
//
// Template text read from a template file corresponds to that file byte
// for byte. Template text written as a Go string literal does not: it
// begins partway into the file and its escape sequences are wider in the
// source than in the value, so offsets there are translated.
type source struct {
	file *token.File

	// base is the offset of the template text within file.
	base int

	// offsets maps each byte offset in the template text to its offset
	// within the file, relative to base. It is nil when the text and the
	// file correspond byte for byte.
	offsets []int
}

// span resolves a range of template text. A range that cannot be located
// resolves to the zero Span, which reports itself invalid.
func (s source) span(t textSpan) Span {
	start, ok := s.offset(t.Off)
	if !ok {
		return Span{}
	}
	end, ok := s.offset(t.Off + t.Len)
	if !ok {
		return Span{}
	}
	return Span{
		Position: s.file.Position(s.file.Pos(start)),
		Length:   end - start,
		End:      s.file.Position(s.file.Pos(end)),
	}
}

// offset translates a byte offset in the template text to one in the
// file. The offset one past the end of the text is valid, so that a
// range can address the end of a template.
func (s source) offset(text int) (int, bool) {
	switch {
	case text < 0:
		return 0, false
	case s.offsets == nil:
		if text > s.file.Size() {
			return 0, false
		}
		return s.base + text, true
	case text >= len(s.offsets):
		return 0, false
	default:
		return s.base + s.offsets[text], true
	}
}

// textFile builds a token.File over template text so that byte offsets
// convert to positions using go/token's own line and column rules.
func textFile(filename, text string) *token.File {
	file := token.NewFileSet().AddFile(filename, -1, len(text))
	// SetLinesForContent records no lines at all for empty content,
	// which would leave every position in an empty template invalid.
	// AddFile's own first line already covers that case.
	if len(text) > 0 {
		file.SetLinesForContent([]byte(text))
	}
	return file
}

// literalOffsets maps every byte offset in a Go string literal's decoded
// value to its byte offset within lit, the literal's source text, and
// ends with the offset just past the value. It reports nil for a literal
// it cannot decode.
//
// The two differ because an escape sequence is wider in the source than
// in the value: every byte a multi byte rune decodes to shares the
// offset of the escape that produced it.
func literalOffsets(lit string) []int {
	if len(lit) < 2 {
		return nil
	}
	quote, body := lit[0], lit[1:len(lit)-1]
	offsets := make([]int, 0, len(body)+1)

	if quote == '`' {
		// Carriage returns are dropped from raw string literals.
		for i := range len(body) {
			if body[i] != '\r' {
				offsets = append(offsets, 1+i)
			}
		}
		return append(offsets, 1+len(body))
	}
	if quote != '"' {
		return nil
	}
	for rest := body; len(rest) > 0; {
		at := 1 + len(body) - len(rest)
		r, multibyte, tail, err := strconv.UnquoteChar(rest, quote)
		if err != nil {
			return nil
		}
		width := 1
		if multibyte {
			if width = utf8.RuneLen(r); width < 0 {
				return nil
			}
		}
		for range width {
			offsets = append(offsets, at)
		}
		rest = tail
	}
	return append(offsets, 1+len(body))
}
