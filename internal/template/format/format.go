// Package format reindents Go HTML template source for muxt fmt. It
// changes only the leading and trailing whitespace of lines that
// already exist and the number of blank lines in a row, using the
// syntax tree of muxt's own template parser for depth and the
// whitespace classifier for which runs the browser lets it change, and
// prints each template action, which never renders, from its parse
// tree in one canonical form (printToken).
package format

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	analysis "github.com/typelate/muxt/internal/analysis/html"
	"github.com/typelate/muxt/internal/muxt"
)

// Option configures the formatter.
type Option func(*formatter)

// Delimiters sets the left and right template delimiters.
// Defaults to "{{" and "}}".
func Delimiters(left, right string) Option {
	return func(f *formatter) {
		f.leftDelim = left
		f.rightDelim = right
	}
}

// Styles sets the author CSS the formatter classifies whitespace with:
// stylesheet files the templates use, templates whose <style> elements
// apply, and whether that is all the author CSS (see
// analysis.WhitespaceOptions). An element whose white-space that CSS
// makes preserve, or leaves unknown, is written as it is in the source.
// Without Styles, or without AuthorCSSKnown, an element with a class or
// id is unknown and is written as it is.
func Styles(options analysis.WhitespaceOptions) Option {
	return func(f *formatter) {
		f.whitespace = options
	}
}

// Node formats the given AST node, which must come from a parsed tree,
// as Source formats a file: it reindents the lines the source already
// has, one tab per level, prints its actions (printToken), and copies
// every other byte from the node's source. It sees only the author CSS
// that Styles gives and the tree's own <style> elements. A tree holding
// markup the template parser read as text but a browser reads as a tag,
// or a self-closed HTML element that is not void, is written as it is
// but for its actions, or only the define body holding the element is,
// when no {{template}} in the tree calls it (see hasUnparsedMarkup and
// ignoredSelfCloses). Its emitter knows only LF
// line breaks, which Source makes sure of before parsing; the tree's
// positions cannot follow such a change, so a node whose source holds a
// carriage return is returned as it is. Should the formatter fail (a bug
// that Source reports as an error), the node's source is returned as it
// is.
func Node(root htt.Node, opts ...Option) string {
	list, ok := root.(*htt.ListNode)
	if !ok {
		list = &htt.ListNode{Nodes: []htt.Node{root}}
	}
	src := root.String()
	if strings.Contains(src, "\r") {
		return src
	}
	out, _, err := newFormatter(opts).format(src, root.Start(), list, nil)
	if err != nil {
		return src
	}
	return out
}

func newFormatter(opts []Option) *formatter {
	f := &formatter{leftDelim: "{{", rightDelim: "}}"}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

type formatter struct {
	leftDelim  string
	rightDelim string
	whitespace analysis.WhitespaceOptions
	keep       func(canonical string) bool // KeepNames
	renames    map[string]string           // the names the last format or actionsOnly changed
	testEdits  []edit                      // edits a test seeds the emitter with
}

// format reindents src, the source of list starting at position base.
// dir holds the file's muxt:fmt regions; it is nil for Node. It also
// returns the spans it left as written.
func (f *formatter) format(src string, base lex.Pos, list *htt.ListNode, dir *directives) (string, []keptSpan, error) {
	whole, bodies := ignoredSelfCloses(list, f.whitespace.Context)
	if whole {
		return f.writtenWhole(src, base, list, dir, blame{reason: ReasonSelfClose, at: noPlace})
	}
	if hasUnparsedMarkup(list.Nodes) {
		return f.writtenWhole(src, base, list, dir, blame{reason: ReasonUnparsedMarkup, at: noPlace})
	}
	trees := []*htt.Tree{{Root: list}}
	styles, unknown := analysis.ComputeWhitespaceCauses(trees, f.whitespace)
	why := make(causes, len(unknown))
	for el, cause := range unknown {
		why[el] = blame{reason: reasonOf(cause), at: noPlace}
	}
	sites := f.callSiteTrees(list, styles)
	// With a template of the package unreadable, call sites may be
	// missing: every body's root mode is unknown.
	var floor rootMode
	if f.whitespace.MissingSheets {
		floor = rootMode{ws: analysis.WhiteSpaceUnknown, why: ReasonSheetsUnread}
	}
	callSiteModes(sites, styles, floor, why)
	moved := analysis.WhiteSpaceMovedMatcher(trees, f.whitespace)
	if b, asIs := unsureMisnested(list, styles, moved, why); asIs {
		return f.writtenWhole(src, base, list, dir, b)
	}
	unsureReopened(list, styles, moved, why)
	if b, asIs := unsureParsedElsewhere(list, styles, f.whitespace.Context, moved, why); asIs {
		return f.writtenWhole(src, base, list, dir, b)
	}
	// The elements made unsure may hold call sites.
	modes := callSiteModes(sites, styles, floor, why)
	verbatimDefines(list, modes, bodies)
	e := newEmitter(src, base, list, f.leftDelim, f.rightDelim, classifyModes(list, styles, modes, why), bodies, dir, f.nameRule())
	e.edits = f.testEdits
	f.renames = e.renames
	out, err := e.emit(list)
	return out, e.regions, err
}

// actionsOnly returns src, the source of list starting at position
// base, with only its actions printed (printToken): the whitespace
// between them is as written. It also returns the spans it left as written.
func (f *formatter) actionsOnly(src string, base lex.Pos, list *htt.ListNode, dir *directives) (string, []keptSpan, error) {
	e := newEmitter(src, base, list, f.leftDelim, f.rightDelim, classes{}, nil, dir, f.nameRule())
	f.renames = e.renames
	out, err := e.apply()
	return out, e.regions, err
}

// writtenWhole is actionsOnly for a source left as written whole for why:
// it returns the one span of all of src, when src has a line to reindent,
// with where the markup that caused it is when why knows.
func (f *formatter) writtenWhole(src string, base lex.Pos, list *htt.ListNode, dir *directives, why blame) (string, []keptSpan, error) {
	out, spans, err := f.actionsOnly(src, base, list, dir)
	whole := keptWhole(src, why.reason)
	if len(whole) > 0 && why.at != noPlace {
		whole[0].at, whole[0].placed = int(why.at-base), true
	}
	return out, append(spans, whole...), err
}

// nameRule is what the emitter renames names by: KeepNames, and the
// package's other templates (the Styles context), whose defines a call
// may resolve to.
func (f *formatter) nameRule() nameRule {
	return nameRule{keep: f.keep, context: f.whitespace.Context}
}

// callSiteTrees returns the trees whose {{template}} calls and {{block}}s
// set the root modes of list's define and block bodies (callSiteModes):
// list's own, and the package's other templates (the Styles context)
// when one of them calls a name list defines, whose elements' white-space
// it then adds to styles. Defines called only from other packages, or
// from Go, are not seen and collapse (spec §2).
func (f *formatter) callSiteTrees(list *htt.ListNode, styles analysis.Whitespaces) []*htt.Tree {
	trees := []*htt.Tree{{Root: list}}
	defined := make(map[string]bool)
	htt.Walk(trees[0], func(_ *htt.Tree, n htt.Node) {
		switch n := n.(type) {
		case *htt.DefineNode:
			defined[n.Name] = true
		case *htt.BlockNode:
			defined[n.Name] = true
		}
	})
	calls := false
	for _, t := range f.whitespace.Context {
		htt.Walk(t, func(_ *htt.Tree, n htt.Node) {
			switch n := n.(type) {
			case *htt.TemplateNode:
				calls = calls || defined[n.Name]
			case *htt.BlockNode:
				calls = calls || defined[n.Name]
			}
		})
	}
	if !calls {
		return trees
	}
	options := f.whitespace
	options.Context = trees
	maps.Copy(styles, analysis.ComputeWhitespace(f.whitespace.Context, options))
	return append(trees, f.whitespace.Context...)
}

// Source formats a Go HTML template file as Node does, with the same
// options: it reads the author CSS Styles gives and the file's <style>
// elements. Only whitespace runs with a line break that the browser
// collapses (or a trim marker removes) change: their trailing spaces go,
// two or more blank lines become one (under pre-line every line break
// stays), and their last line is reindented. First, every line ending
// in the file becomes LF: CR LF and a lone CR, everywhere (raw text,
// attribute values, comments, preserved and muxt:fmt off regions), as
// the HTML parser does before tokenizing (§13.2.3.5) and as gofmt does
// for Go. Every action outside a muxt:fmt region is printed from its
// parse tree (printToken), a route name in it as CanonicalName writes
// it unless KeepNames keeps it (planRenames). Every other byte is the source's, so the
// file's final newline, or its lack of one, is as written. A file with
// no HTML element is not a page (a plain-text email, a text-only
// partial), so its whitespace is all preserved and Source changes only
// its line endings and actions. Should the printed actions not parse
// as the source's (a formatter bug), Source returns an error.
func Source(filename, src string, opts ...Option) (string, error) {
	out, _, err := SourceRegions(filename, src, opts...)
	return out, err
}

// SourceRegions formats src as Source does and also returns the regions it
// left as written: the outermost parts, in source order, whose lines it
// could have reindented but could not be sure a change is invisible. A
// part whose content is on one line is no region. Lines and columns are
// those of src with LF line endings.
func SourceRegions(filename, src string, opts ...Option) (string, []Region, error) {
	src = normalizeLineEndings(src)
	f := newFormatter(opts)
	tree, err := f.parse(filename, src)
	if err != nil {
		return "", nil, err
	}
	dir, err := scanDirectives(filename, src, tree.Root, f.leftDelim, f.rightDelim)
	if err != nil {
		return "", nil, err
	}
	if whole, ok := dir.wholeFile(tree.Root); ok {
		var spans []keptSpan
		if hasLineToReindent(src) {
			spans = append(spans, keptSpan{start: whole.start, end: len(src), reason: ReasonDirective, verb: whole.verb})
		}
		return src, placeRegions(src, spans), nil
	}
	var (
		out   string
		spans []keptSpan
	)
	if hasElement(tree) {
		out, spans, err = f.format(src, 0, tree.Root, dir)
	} else {
		out, spans, err = f.actionsOnly(src, 0, tree.Root, dir)
		spans = append(spans, keptWhole(src, ReasonNoElement)...)
	}
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", filename, err)
	}
	if out != src {
		if err := f.checkReparse(filename, tree, out); err != nil {
			return "", nil, err
		}
	}
	return out, collapseUnread(spans, placeRegions(src, spans)), nil
}

// checkReparse reports errActionChanged unless out, the formatted source
// of tree, parses to the same actions: the same shapes but for the
// names the emitter changed (f.renames), each everywhere it appears,
// and as many distinct define and block names, so a rename never
// merges two defines.
func (f *formatter) checkReparse(filename string, tree *htt.Tree, out string) error {
	again, err := f.parse(filename, out)
	if err != nil || !slices.Equal(actionShapes(tree.Root, renamed(f.renames)), actionShapes(again.Root, nil)) ||
		len(definedNames(tree.Root)) != len(definedNames(again.Root)) {
		return fmt.Errorf("%s: %w", filename, errActionChanged)
	}
	return nil
}

func (f *formatter) parse(filename, src string) (*htt.Tree, error) {
	return htt.ParseTree(filename, filename, src, nil, lex.Options{
		EmitComment: true,
		ParseHTML:   true,
		BreakOK:     true,
		ContinueOK:  true,
		LeftDelim:   f.leftDelim,
		RightDelim:  f.rightDelim,
	})
}

// normalizeLineEndings returns src with CR LF and lone CR written as
// LF. Positions in the tree Source parses refer to its result.
func normalizeLineEndings(src string) string {
	if !strings.Contains(src, "\r") {
		return src
	}
	return strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
}

// ignoredSelfCloses finds the HTML elements that are not void written
// with a self-closing slash (<pre/>, <div/>). The browser ignores the
// slash outside SVG and MathML content, so the content after the tag is
// the element's in the browser's tree and its sibling in the template
// tree: the two disagree from there on, as with hasUnparsedMarkup. One
// inside a define body leaves that body as written (bodies); its other
// defines are independent templates. One outside any define, or in a
// define or block the file calls with {{template}} or that is a block
// (rendered in place), leaves the whole file as written (whole).
//
// A define's or block's body is the content of the places that render
// it: the {{template}} calls of root and of context, the package's other
// templates, and where a block stands. When each of them is SVG or
// MathML content, so is the body, and the slash closes there: a define
// of <path/> called only inside <svg> is no obstacle. With no such
// place, or with one of them HTML, the body is HTML content; so is the
// body of a route, which Go executes.
func ignoredSelfCloses(root *htt.ListNode, context []*htt.Tree) (whole bool, bodies map[*htt.DefineNode]Reason) {
	s := selfCloseScan{
		bodies:   make(map[*htt.DefineNode]Reason),
		names:    make(map[string]bool),
		defined:  make(map[string]*htt.ListNode),
		sites:    make(map[string]int),
		seen:     make(map[string]int),
		html:     make(map[string]bool),
		breakout: make(map[string]bool),
	}
	define := func(name string, body *htt.ListNode) {
		if _, ok := s.defined[name]; !ok {
			s.defined[name] = body
		}
		if _, route := muxt.ParseDefinitionName(name); route {
			s.html[name] = true
		}
	}
	for _, tree := range append([]*htt.Tree{{Root: root}}, context...) {
		htt.Walk(tree, func(_ *htt.Tree, n htt.Node) {
			switch n := n.(type) {
			case *htt.DefineNode:
				define(n.Name, n.Body)
			case *htt.BlockNode:
				define(n.Name, n.Body)
				s.sites[n.Name]++
			case *htt.TemplateNode:
				s.sites[n.Name]++
			}
		})
	}
	// A body rendered only from other bodies is HTML content when one of
	// them is, so the scan repeats until it learns of no new HTML place.
	// It starts from every rendered body being SVG or MathML content, and
	// each pass starts its findings over.
	for {
		s.whole, s.learned = false, false
		clear(s.bodies)
		clear(s.names)
		clear(s.seen)
		s.scan(root.Nodes, false, new(bool), nil)
		s.elsewhere = true
		for _, tree := range context {
			if tree != nil && tree.Root != nil {
				s.scan(tree.Root.Nodes, false, new(bool), nil)
			}
		}
		s.elsewhere = false
		// A place the scan does not reach, such as an attribute value,
		// is taken for HTML content.
		for name, sites := range s.sites {
			if s.seen[name] < sites && !s.html[name] {
				s.html[name], s.learned = true, true
			}
		}
		if !s.learned {
			break
		}
	}
	if s.whole {
		return true, nil
	}
	htt.Walk(&htt.Tree{Root: root}, func(_ *htt.Tree, n htt.Node) {
		if call, ok := n.(*htt.TemplateNode); ok && s.names[call.Name] {
			s.whole = true
		}
	})
	if s.whole {
		return true, nil
	}
	return false, s.bodies
}

type selfCloseScan struct {
	whole  bool
	bodies map[*htt.DefineNode]Reason // each is ReasonSelfClose
	names  map[string]bool            // defines and blocks holding one

	// defined is the body of each define and block of the file, by name.
	defined map[string]*htt.ListNode
	// sites counts the places of the file that render each name: a
	// {{template}} call, or a block where it stands. seen counts the
	// ones a pass came to.
	sites, seen map[string]int
	// html are the names one of those places renders in HTML content.
	// learned reports that a pass added to it.
	html    map[string]bool
	learned bool
	// breakout is whether a body, rendered in SVG or MathML content,
	// holds a start tag that pops the browser out of it (breaksOut).
	breakout map[string]bool
	// following reports a pass that only follows the browser out of
	// foreign content: it records no place and finds no self-close.
	following bool
	// elsewhere reports that the scan is in one of the package's other
	// templates: it records the places and finds no self-close, which
	// is that template's to find.
	elsewhere bool
}

// scan walks nodes, which are SVG or MathML content when foreign. broke
// is shared by the content of one foreign root: once an HTML breakout
// start tag (HTML §13.2.6.5) pops the browser out of foreign content,
// what follows is HTML too. enclosing are the defines and blocks nodes
// are in, outermost first.
func (s *selfCloseScan) scan(nodes []htt.Node, foreign bool, broke *bool, enclosing []htt.Node) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *htt.HTMLDocumentFragmentNode:
			s.scan(n.Children, foreign, broke, enclosing)
		case *htt.HTMLElementNode:
			tag := strings.ToLower(n.TagName)
			if foreign && breakoutTags[tag] {
				*broke = true
			}
			inForeign := foreign && !*broke
			childBroke := broke
			if !inForeign && (tag == "svg" || tag == "math") {
				inForeign = true
				childBroke = new(bool)
			}
			if n.Void && !voidElements[tag] && !inForeign && !s.following && !s.elsewhere {
				s.found(enclosing)
			}
			if inForeign && integrationPoints[tag] {
				s.scan(n.Children, false, new(bool), enclosing)
			} else {
				s.scan(n.Children, inForeign, childBroke, enclosing)
			}
		case *htt.IfNode, *htt.WithNode, *htt.RangeNode:
			b := branchOf(n)
			if b.List != nil {
				s.scan(b.List.Nodes, foreign, broke, enclosing)
			}
			if b.ElseList != nil {
				s.scan(b.ElseList.Nodes, foreign, broke, enclosing)
			}
		case *htt.TemplateNode:
			inForeign := foreign && !*broke
			s.rendered(n.Name, inForeign)
			if inForeign && s.breaksOut(n.Name) {
				*broke = true
			}
		case *htt.DefineNode:
			if n.Body == nil || s.following {
				continue
			}
			// With no place in the file that renders it, a body is HTML
			// content: its callers are unknown.
			s.scan(n.Body.Nodes, s.onlyForeign(n.Name), new(bool), append(enclosing, n))
		case *htt.BlockNode:
			// A block is rendered where it stands.
			inForeign := foreign && !*broke
			s.rendered(n.Name, inForeign)
			switch {
			case n.Body == nil:
			case s.following:
				s.scan(n.Body.Nodes, foreign, broke, nil)
			case s.onlyForeign(n.Name):
				s.scan(n.Body.Nodes, true, broke, append(enclosing, n))
			default:
				s.scan(n.Body.Nodes, false, new(bool), append(enclosing, n))
				if inForeign && s.breaksOut(n.Name) {
					*broke = true
				}
			}
		}
	}
}

// rendered records that the file renders the define or block name in
// SVG or MathML content when inForeign, and in HTML content otherwise.
func (s *selfCloseScan) rendered(name string, inForeign bool) {
	if s.following {
		return
	}
	s.seen[name]++
	if !inForeign && !s.html[name] {
		s.html[name], s.learned = true, true
	}
}

// onlyForeign reports whether the file renders name, and only in SVG or
// MathML content, as far as the scan has learned.
func (s *selfCloseScan) onlyForeign(name string) bool {
	return s.sites[name] > 0 && !s.html[name]
}

// breaksOut reports whether the body of name, rendered in SVG or MathML
// content, pops the browser out of it, so that what follows the call is
// HTML content. A body the file does not define is taken not to, as a
// call was before bodies were followed; so is a body that calls itself,
// until its own tags say otherwise.
func (s *selfCloseScan) breaksOut(name string) bool {
	if out, ok := s.breakout[name]; ok {
		return out
	}
	s.breakout[name] = false
	body := s.defined[name]
	if body == nil {
		return false
	}
	follow := *s
	follow.following = true
	broke := new(bool)
	follow.scan(body.Nodes, true, broke, nil)
	s.breakout[name] = *broke
	return *broke
}

// found records an ignored self-close inside enclosing.
func (s *selfCloseScan) found(enclosing []htt.Node) {
	var define *htt.DefineNode
	for _, e := range enclosing {
		switch e := e.(type) {
		case *htt.DefineNode:
			s.names[e.Name] = true
			define = e
		case *htt.BlockNode:
			s.names[e.Name] = true
			s.whole = true // a block renders in place
		}
	}
	if define == nil {
		s.whole = true
		return
	}
	s.bodies[define] = ReasonSelfClose
}

// breakoutTags are the start tags that end SVG and MathML content (HTML
// §13.2.6.5, "any other start tag" in foreign content). font breaks out
// only with a color, face or size attribute; it is listed whatever its
// attributes, which errs toward HTML, the cautious side.
var breakoutTags = map[string]bool{
	"b": true, "big": true, "blockquote": true, "body": true, "br": true,
	"center": true, "code": true, "dd": true, "div": true, "dl": true,
	"dt": true, "em": true, "embed": true, "font": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"head": true, "hr": true, "i": true, "img": true, "li": true,
	"listing": true, "menu": true, "meta": true, "nobr": true, "ol": true,
	"p": true, "pre": true, "ruby": true, "s": true, "small": true,
	"span": true, "strong": true, "strike": true, "sub": true, "sup": true,
	"table": true, "tt": true, "u": true, "ul": true, "var": true,
}

// integrationPoints are the SVG and MathML elements whose content is
// HTML again (HTML §13.2.6.5): SVG foreignObject, desc and title, and
// MathML annotation-xml and text integration points. Matching them by
// local name only errs toward HTML, which is the cautious side.
var integrationPoints = map[string]bool{
	"foreignobject": true, "desc": true, "title": true,
	"mi": true, "mo": true, "mn": true, "ms": true, "mtext": true, "annotation-xml": true,
}

// hasUnparsedMarkup reports whether text in nodes, outside raw text and
// RCDATA elements and comments, holds markup the template parser read as
// text that changes how a browser tokenizes the rest of the file (see
// unreadMarkupIn). The two trees then disagree from there on, and the
// whitespace after it cannot be classified. Other unread markup is
// handled where it stands (unsureMisnested).
// A bogus comment or processing instruction the parser read as one node
// (<!x>, <?x>) is unparsed markup too: html/template writes its < as
// &lt;, so the browser reads what follows as text and markup, a raw text
// start tag (<!<style>) included. So is a comment that html/template
// delimits differently from the parser (analysis.CommentDelimitedAlike):
// the parser splits text from the comment that html/template does not,
// and the formatter, which writes a comment with a --> close, would
// change what html/template strips, so the file is written as it is.
func hasUnparsedMarkup(nodes []htt.Node) bool {
	for _, n := range nodes {
		switch n := n.(type) {
		case *htt.HTMLDoctypeNode:
			if !analysis.IsDoctype(n) {
				return true
			}
		case *htt.HTMLCommentNode:
			if !analysis.CommentDelimitedAlike(n) {
				return true
			}
		case *htt.TextNode:
			if unreadMarkupIn(n.Text) == unreadRetokenizes {
				return true
			}
		case *htt.HTMLDocumentFragmentNode:
			if hasUnparsedMarkup(n.Children) {
				return true
			}
		case *htt.HTMLElementNode:
			if !rawTextTags[strings.ToLower(n.TagName)] && hasUnparsedMarkup(n.Children) {
				return true
			}
		case *htt.IfNode, *htt.WithNode, *htt.RangeNode:
			b := branchOf(n)
			if b.List != nil && hasUnparsedMarkup(b.List.Nodes) || b.ElseList != nil && hasUnparsedMarkup(b.ElseList.Nodes) {
				return true
			}
		case *htt.DefineNode:
			if n.Body != nil && hasUnparsedMarkup(n.Body.Nodes) {
				return true
			}
		case *htt.BlockNode:
			if n.Body != nil && hasUnparsedMarkup(n.Body.Nodes) {
				return true
			}
		}
	}
	return false
}

// unreadMarkup is what a < in text the template parser did not read as
// markup means to a browser.
type unreadMarkup uint8

const (
	unreadNone unreadMarkup = iota
	// unreadEndTag is an end tag the parser could not match (</b>).
	unreadEndTag
	// unreadTag is a start tag the parser could not read, such as
	// <li{{if .Done}} class="done"{{end}}>: an element the template tree
	// does not have.
	unreadTag
	// unreadRetokenizes changes how the rest of the file tokenizes: a
	// raw text or RCDATA start tag (<textarea </textarea>), a <! or <?
	// (bogus comment, CDATA, doctype), or </ then a non-letter.
	unreadRetokenizes
)

// unreadMarkupIn reports the strongest unread markup in text.
func unreadMarkupIn(text []byte) unreadMarkup {
	kind, _ := unreadMarkupAt(text)
	return kind
}

// unreadMarkupAt is unreadMarkupIn with the offset in text of the < of the
// first markup of that kind.
func unreadMarkupAt(text []byte) (unreadMarkup, int) {
	found, at := unreadNone, 0
	for i := 0; i+1 < len(text); i++ {
		if text[i] != '<' {
			continue
		}
		switch c := text[i+1]; {
		case c == '!', c == '?':
			return unreadRetokenizes, i
		case c == '/' && (i+2 >= len(text) || !isASCIILetter(text[i+2])):
			return unreadRetokenizes, i
		case c == '/':
			if found < unreadEndTag {
				found, at = unreadEndTag, i
			}
		case isASCIILetter(c):
			end := i + 1
			for end < len(text) && !isTagNameEnd(text[end]) {
				end++
			}
			if rawTextTags[strings.ToLower(string(text[i+1:end]))] {
				return unreadRetokenizes, i
			}
			if found < unreadTag {
				found, at = unreadTag, i
			}
		}
	}
	return found, at
}

// isTagNameEnd reports whether c ends a tag name (HTML §13.2.5.8), or
// starts a template action that the parser split the tag at.
func isTagNameEnd(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\f', '/', '>', '{':
		return true
	}
	return false
}

func isASCIILetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

// rawTextTags name the elements whose content the HTML tokenizer reads
// as text up to their end tag (raw text and RCDATA, HTML §13.1.2), with
// scripting enabled.
var rawTextTags = map[string]bool{
	"script": true, "style": true, "textarea": true, "title": true, "xmp": true,
	"iframe": true, "noembed": true, "noframes": true, "noscript": true, "plaintext": true,
}

func hasElement(tree *htt.Tree) bool {
	found := false
	htt.Walk(tree, func(_ *htt.Tree, n htt.Node) {
		if _, ok := n.(*htt.HTMLElementNode); ok {
			found = true
		}
	})
	return found
}

// voidElements are the HTML elements with no content (as the template
// parser's list). A self-closing slash on any other HTML element outside
// foreign content is ignored by the browser (ignoredSelfCloses).
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true,
	"source": true, "track": true, "wbr": true,
}
