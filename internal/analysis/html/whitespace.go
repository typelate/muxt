package analysis

import (
	"cmp"
	"go/token"
	"slices"
	"strings"
	"sync"

	"github.com/typelate/htt"

	"github.com/typelate/muxt/internal/css/csstree"
	"github.com/typelate/muxt/internal/template/selectors"
)

// Display is the class of an element's outer display type: only the
// distinctions that matter to whitespace.
type Display uint8

const (
	DisplayInline        Display = iota // the CSS initial value
	DisplayBlock                        // block, list-item, flow-root, table, flex, grid, table-caption, …
	DisplayTableInternal                // table-row-group … table-cell, table-column(-group)
	DisplayAtomic                       // inline-block, inline-table, inline-flex, inline-grid, replaced elements
	DisplayNewline                      // br
	DisplayNone
	DisplayContents
	DisplayUnknown
)

func (d Display) String() string {
	switch d {
	case DisplayInline:
		return "inline"
	case DisplayBlock:
		return "block"
	case DisplayTableInternal:
		return "table-internal"
	case DisplayAtomic:
		return "atomic"
	case DisplayNewline:
		return "newline"
	case DisplayNone:
		return "none"
	case DisplayContents:
		return "contents"
	}
	return "unknown"
}

// WhiteSpace is the class of an element's white-space handling.
type WhiteSpace uint8

const (
	WhiteSpaceCollapse       WhiteSpace = iota // normal, nowrap
	WhiteSpacePreserveBreaks                   // pre-line
	WhiteSpacePreserve                         // pre, pre-wrap, break-spaces, white-space-collapse: preserve|break-spaces|preserve-spaces; raw text and RCDATA
	WhiteSpaceUnknown

	// whiteSpaceInherit is a declared value that takes the parent's.
	whiteSpaceInherit
)

func (w WhiteSpace) String() string {
	switch w {
	case WhiteSpaceCollapse:
		return "collapse"
	case WhiteSpacePreserveBreaks:
		return "preserve-breaks"
	case WhiteSpacePreserve:
		return "preserve"
	case whiteSpaceInherit:
		return "inherit"
	}
	return "unknown"
}

// Whitespace is what an element's whitespace handling depends on.
// WhiteSpace is the computed (inherited) value.
type Whitespace struct {
	Display    Display
	WhiteSpace WhiteSpace
}

// WhitespaceOptions is the author CSS ComputeWhitespace sees besides the
// <style> elements and style attributes of the trees it classifies.
type WhitespaceOptions struct {
	// Context holds templates whose <style> elements apply but whose
	// elements are not classified.
	Context []*htt.Tree
	// Sheets are stylesheet files the templates use.
	Sheets []Stylesheet
	// AuthorCSSKnown reports that Sheets and the <style> elements are all
	// the author CSS (the templates' package was loaded), even when there
	// is none. Without it an element with a class or id is unknown, whatever
	// <style> elements or sheets are visible: they may not be all the CSS.
	AuthorCSSKnown bool
	// MissingSheets reports a stylesheet the templates use that could not
	// be loaded: author CSS may set anything on any element.
	MissingSheets bool
}

// Whitespaces maps the elements of templates to their whitespace handling.
type Whitespaces map[*htt.HTMLElementNode]Whitespace

// ComputeWhitespace classifies every element of trees. Author CSS is the
// <style> elements and style attributes of trees and options.Context, plus
// options.Sheets. With options.MissingSheets, author CSS may also set
// anything on any element.
//
// The cascade has two origins: the HTML Standard's user-agent style sheet
// (ua.css) and the author CSS. A rule that may or may not apply (its
// selector depends on template data, it sits in @media, @supports,
// @container or @layer, or in a template branch) makes a property unknown
// when it could beat the rule that certainly applies with a different
// value. An element that floats or is absolutely positioned (float other
// than none, position absolute or fixed) and is not display: none has
// unknown display, since it is out of the inline flow. An element whose
// style attribute holds an action is unknown, and so is one with a class
// or id unless options.AuthorCSSKnown. A class or id whose value is an
// action, or that a template branch may add, is left to the selector
// matcher, which answers Maybe for the selectors it could match: it makes
// white-space unknown only through a rule that declares white-space,
// white-space-collapse or all, so a class no such rule can match is
// harmless (its display may still be unknown).
// White-space inherits; preserve and unknown white-space inherit to every
// descendant whatever its own CSS says. Define and block bodies inherit
// collapse.
func ComputeWhitespace(trees []*htt.Tree, options WhitespaceOptions) Whitespaces {
	styles, _ := ComputeWhitespaceCauses(trees, options)
	return styles
}

// UnknownCause is why an element's white-space is unknown. It is kept
// apart from Whitespace so that value, which tests compare as a pair,
// does not change.
type UnknownCause uint8

const (
	// CauseNone is no cause: the element's white-space is known.
	CauseNone UnknownCause = iota
	// CauseSheetsUnread is a rule that applies to any element: a
	// stylesheet that was not loaded (MissingSheets), CSS that does not
	// parse, or an @import that is not resolved.
	CauseSheetsUnread
	// CauseRuleMayMatch is a rule that may match and sets white-space: a
	// class that is an action, @media, @layer, a rule in a template
	// branch. More than one white-space may win.
	CauseRuleMayMatch
	// CauseStyleMayChange is an action in the style attribute, in an
	// attribute name or in attribute position, which may write the style.
	CauseStyleMayChange
	// CauseNoPackage is a class or id when the author CSS is not known to
	// be all of it (no Go package embeds the file).
	CauseNoPackage
)

// Causes maps the elements whose white-space is unknown to why. An
// element whose white-space is known has no entry.
type Causes map[*htt.HTMLElementNode]UnknownCause

// ComputeWhitespaceCauses is ComputeWhitespace and also says why each
// element whose white-space is unknown is. An element with more than one
// cause has the first of this order: the parent's (white-space is
// inherited), its attributes', an unread stylesheet, then a rule that may
// match.
func ComputeWhitespaceCauses(trees []*htt.Tree, options WhitespaceOptions) (Whitespaces, Causes) {
	return computeWhitespace(trees, options, authorRules(trees, options))
}

// computeWhitespace is ComputeWhitespaceCauses with the author rules given.
func computeWhitespace(trees []*htt.Tree, options WhitespaceOptions, author []cssRule) (Whitespaces, Causes) {
	c := cascade{rules: sheetCSS{css: cssText{text: uaCSS}}.rules(false, 0, nil)}
	c.rules = append(c.rules, author...)
	c.authorVisible = options.AuthorCSSKnown
	c.sites = callSites(append(slices.Clip(trees), options.Context...))
	c.segments = make(map[callSite]*segment)
	c.matches = make(map[compoundAt]selectors.Trit)
	c.beyond = make(map[beyondKey]selectors.Trit)
	c.regionCalls = make(map[htt.Node]bool)
	c.fileHas = make(map[htt.Node]map[string]bool)
	c.implied = make(map[string]*htt.HTMLElementNode)
	out := computed{styles: make(Whitespaces), causes: make(Causes)}
	for _, root := range templateRoots(trees) {
		c.walk(root, WhiteSpaceCollapse, CauseNone, out)
	}
	return out.styles, out.causes
}

// authorRules returns the display and white-space rules of the author
// CSS ComputeWhitespace sees for trees and options.
func authorRules(trees []*htt.Tree, options WhitespaceOptions) []cssRule {
	authors := authorSheets(slices.Concat(trees, options.Context), options.Sheets)
	var filenames []string
	for _, sheet := range options.Sheets {
		filenames = append(filenames, sheet.Filename)
	}
	var rules []cssRule
	for i, sheet := range authors {
		rules = append(rules, sheet.rules(true, i+1, filenames)...)
	}
	if options.MissingSheets {
		rules = append(rules, cssRule{anyElement: true, maybe: true, author: true, sheet: len(authors) + 1, declarations: unknownDeclarations()})
	}
	return rules
}

// MovedMatcher answers whether the author CSS that declares white-space
// (white-space, white-space-collapse or all) may match an element the
// browser builds somewhere other than where the template tree puts it
// differently there. ComputeWhitespace matches selectors in the template
// tree; a misnested, foster-parented, dropped or reopened element is
// matched by the browser in its own tree. Only a selector with a
// combinator or a pseudo-class that looks at other elements can tell the
// two places apart. The zero value matches nothing.
type MovedMatcher struct {
	// all reports a rule that may match any moved element differently:
	// one with :has, a structural pseudo-class, a :not, :is or :where
	// holding a combinator, a compound the selectors package cannot
	// compile, or unknown selectors.
	all   bool
	rules []movedRule
	// collapsing are the rules whose white-space values all collapse
	// (normal, nowrap, …), and baseline is the white-space of every
	// element without them: such a rule cannot change the answer for an
	// element that collapses without it (MayChange).
	collapsing []movedRule
	baseline   func() Whitespaces
}

// movedRule is a selector with a combinator: its subject compound, and
// the compounds immediately left of a + or ~ combinator.
type movedRule struct {
	subject  selectors.Selector
	siblings []selectors.Selector
}

// WhiteSpaceMovedMatcher returns the MovedMatcher of the author CSS that
// ComputeWhitespace sees for trees and options. The user-agent sheet's
// rules with combinators (nobr wbr, select option) only set collapsing
// values and do not count.
func WhiteSpaceMovedMatcher(trees []*htt.Tree, options WhitespaceOptions) MovedMatcher {
	var m MovedMatcher
	rules := authorRules(trees, options)
	var others []cssRule // the rules not in m.collapsing
	for _, rule := range rules {
		if !slices.ContainsFunc(rule.declarations, func(d cssDeclaration) bool { return d.property == propertyWhiteSpace }) {
			others = append(others, rule)
			continue
		}
		if rule.anyElement {
			m.all = true
			continue
		}
		collapsing := !slices.ContainsFunc(rule.declarations, func(d cssDeclaration) bool {
			return d.property == propertyWhiteSpace && WhiteSpace(d.value) != WhiteSpaceCollapse
		})
		moved := &m.rules
		if collapsing {
			moved = &m.collapsing
		}
		before := len(*moved)
		for _, sel := range rule.selectors {
			for _, query := range splitTopLevel(sel.query, ',') {
				r, simple, ok := compileMovedRule(query)
				switch {
				case !ok:
					m.all = true
				case !simple:
					*moved = append(*moved, r)
				}
			}
		}
		if !collapsing || len(*moved) == before {
			others = append(others, rule)
		}
	}
	m.baseline = sync.OnceValue(func() Whitespaces {
		styles, _ := computeWhitespace(trees, options, others)
		return styles
	})
	return m
}

// MayMatch reports whether a white-space rule may match one of moved, or
// one of their descendants, differently in the browser's tree: a rule
// that may match any moved element, a subject compound that may match
// (yes or maybe) one of moved or their descendants, or a compound left of
// a + or ~ combinator that may match one of moved, whose new siblings may
// then match. Compounds left of a descendant or child combinator need no
// check: the subject they constrain is moved or below a moved element.
func (m MovedMatcher) MayMatch(moved []*htt.HTMLElementNode) bool {
	if m.all {
		return true
	}
	if len(moved) == 0 {
		return false
	}
	below := descendants(moved)
	return mayMatch(m.rules, moved, below, true) || mayMatch(m.collapsing, moved, below, true)
}

// MayChange is MayMatch for moved, elements the browser builds under an
// element whose white-space is owner, except that a rule whose
// white-space values all collapse counts only through its + or ~
// compounds, or when owner does not collapse, or one of moved or their
// descendants that its subject may match does not collapse without such
// rules. Whether such a rule matches an element that collapses without
// it cannot change the element's white-space: it collapses either way.
//
// The discount is for collapsing rules only. A rule with a preserving
// value counts through its subject even on an element that preserves
// without it, since the preserving values differ from each other.
func (m MovedMatcher) MayChange(moved []*htt.HTMLElementNode, owner WhiteSpace) bool {
	if m.all {
		return true
	}
	if len(moved) == 0 {
		return false
	}
	below := descendants(moved)
	if mayMatch(m.rules, moved, below, true) || mayMatch(m.collapsing, moved, below, false) {
		return true
	}
	var matched []*htt.HTMLElementNode
	for _, el := range slices.Concat(moved, below) {
		if mayMatch(m.collapsing, []*htt.HTMLElementNode{el}, nil, true) {
			matched = append(matched, el)
		}
	}
	if len(matched) == 0 {
		return false
	}
	if owner != WhiteSpaceCollapse {
		return true
	}
	baseline := m.baseline()
	return slices.ContainsFunc(matched, func(el *htt.HTMLElementNode) bool {
		ws, ok := baseline[el]
		return !ok || ws.WhiteSpace != WhiteSpaceCollapse
	})
}

func descendants(elements []*htt.HTMLElementNode) []*htt.HTMLElementNode {
	var below []*htt.HTMLElementNode
	for _, el := range elements {
		collectDescendants(&below, el.Children)
	}
	return below
}

// mayMatch reports whether one of rules may match one of moved, or of
// below, their descendants: through its subject compound when subjects
// is set, or a compound left of a + or ~ combinator.
func mayMatch(rules []movedRule, moved, below []*htt.HTMLElementNode, subjects bool) bool {
	matches := func(sel selectors.Selector, elements []*htt.HTMLElementNode) bool {
		return slices.ContainsFunc(elements, func(el *htt.HTMLElementNode) bool {
			ok, _ := sel.Matches(el)
			return ok
		})
	}
	for _, r := range rules {
		if subjects && (matches(r.subject, moved) || matches(r.subject, below)) {
			return true
		}
		for _, sib := range r.siblings {
			if matches(sib, moved) {
				return true
			}
		}
	}
	return false
}

func collectDescendants(out *[]*htt.HTMLElementNode, nodes []htt.Node) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *htt.HTMLElementNode:
			*out = append(*out, n)
			collectDescendants(out, n.Children)
		case *htt.HTMLDocumentFragmentNode:
			collectDescendants(out, n.Children)
		case *htt.ListNode:
			if n != nil {
				collectDescendants(out, n.Nodes)
			}
		case *htt.IfNode:
			collectDescendants(out, []htt.Node{n.List, n.ElseList})
		case *htt.RangeNode:
			collectDescendants(out, []htt.Node{n.List, n.ElseList})
		case *htt.WithNode:
			collectDescendants(out, []htt.Node{n.List, n.ElseList})
		}
	}
}

// globalPseudoClasses are the pseudo-classes whose match depends on other
// elements in a way MovedMatcher does not follow: the relational :has and
// the structural ones.
var globalPseudoClasses = []string{
	":has(", ":nth-", ":first-child", ":last-child", ":only-child",
	":first-of-type", ":last-of-type", ":only-of-type", ":empty", ":root", ":scope",
}

// compileMovedRule reads query, one complex selector with its nesting
// resolved. simple reports that it has no combinator and no global
// pseudo-class: its match does not depend on where the element is. ok
// false means the rule may match any moved element.
func compileMovedRule(query string) (r movedRule, simple, ok bool) {
	compounds, combinators, groups := splitSelector(query)
	text := strings.ToLower(query)
	for _, p := range globalPseudoClasses {
		if strings.Contains(text, p) {
			return movedRule{}, false, false
		}
	}
	if nestedCombinator(groups) {
		return movedRule{}, false, false // :not, :is or :where holding a combinator
	}
	if len(combinators) == 0 {
		return movedRule{}, true, true
	}
	compile := func(compound string) (selectors.Selector, bool) {
		sel, err := selectors.Compile(compound)
		return sel, err == nil
	}
	subject, ok := compile(compounds[len(compounds)-1])
	if !ok {
		return movedRule{}, false, false
	}
	r.subject = subject
	for i, c := range combinators {
		if c != '+' && c != '~' {
			continue
		}
		sib, ok := compile(compounds[i])
		if !ok {
			return movedRule{}, false, false
		}
		r.siblings = append(r.siblings, sib)
	}
	return r, false, true
}

// nestedCombinator reports whether a combinator occurs at any depth in
// groups, the texts of parenthesized groups (:not(:is(p div))).
func nestedCombinator(groups []string) bool {
	for _, g := range groups {
		for _, inner := range splitTopLevel(g, ',') {
			_, combinators, nested := splitSelector(inner)
			if len(combinators) > 0 || nestedCombinator(nested) {
				return true
			}
		}
	}
	return false
}

// splitSelector splits a complex selector into its compounds and the
// combinators between them (' ' for descendant, '>', '+', '~'), and
// returns the text inside every parenthesized group at the top level.
// Brackets, strings and escapes are skipped.
func splitSelector(query string) (compounds []string, combinators []byte, groups []string) {
	var (
		cur      strings.Builder
		pending  byte // the combinator seen since the last compound
		quote    byte
		brackets int
		parens   int
		group    int // start of the current top-level parenthesized group
	)
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		if len(compounds) > 0 {
			combinators = append(combinators, cmp.Or(pending, ' '))
		}
		compounds = append(compounds, cur.String())
		cur.Reset()
		pending = 0
	}
	for i := 0; i < len(query); i++ {
		ch := query[i]
		if quote == 0 && brackets == 0 && parens == 0 {
			switch ch {
			case ' ', '\t', '\n', '\r', '\f':
				flush()
				continue
			case '>', '+', '~':
				flush()
				pending = ch
				continue
			}
		}
		cur.WriteByte(ch)
		switch {
		case ch == '\\':
			if i+1 < len(query) {
				i++
				cur.WriteByte(query[i])
			}
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '[':
			brackets++
		case ch == ']':
			brackets--
		case brackets > 0:
		case ch == '(':
			if parens == 0 {
				group = i + 1
			}
			parens++
		case ch == ')':
			parens--
			if parens == 0 {
				groups = append(groups, query[group:i])
			}
		}
	}
	flush()
	return compounds, combinators, groups
}

// splitTopLevel splits s at each sep outside brackets, parentheses,
// strings and escapes.
func splitTopLevel(s string, sep byte) []string {
	var (
		out      []string
		start    int
		quote    byte
		brackets int
		parens   int
	)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\\':
			i++
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '[':
			brackets++
		case ch == ']':
			brackets--
		case ch == '(':
			parens++
		case ch == ')':
			parens--
		case ch == sep && brackets == 0 && parens == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// cascade holds the style rules of both origins.
type cascade struct {
	rules         []cssRule
	authorVisible bool
	// sites are the nodes that hold each {{template}} call and {{block}},
	// by name: the logical parents of the define and block bodies of that
	// name (callSites).
	sites       map[string][]callSite
	segments    map[callSite]*segment
	matches     map[compoundAt]selectors.Trit
	beyond      map[beyondKey]selectors.Trit
	regionCalls map[htt.Node]bool
	fileHas     map[htt.Node]map[string]bool
	implied     map[string]*htt.HTMLElementNode
}

// computed is what walk records: the white-space of each element, and why
// the unknown ones are.
type computed struct {
	styles Whitespaces
	causes Causes
}

// walk classifies n and what is below it. parent is the white-space of the
// element above n, and why is its cause when that is unknown: an element
// inherits unknown white-space and the reason for it.
func (c *cascade) walk(n htt.Node, parent WhiteSpace, why UnknownCause, out computed) {
	switch n := n.(type) {
	case *htt.HTMLElementNode:
		ws, cause := c.classify(n, parent, why)
		out.styles[n] = ws
		if cause != CauseNone {
			out.causes[n] = cause
		}
		c.walkEach(n.Children, ws.WhiteSpace, cause, out)
	case *htt.HTMLDocumentFragmentNode:
		c.walkEach(n.Children, parent, why, out)
	case *htt.ListNode:
		if n != nil {
			c.walkEach(n.Nodes, parent, why, out)
		}
	case *htt.IfNode:
		c.walk(n.List, parent, why, out)
		c.walk(n.ElseList, parent, why, out)
	case *htt.RangeNode:
		c.walk(n.List, parent, why, out)
		c.walk(n.ElseList, parent, why, out)
	case *htt.WithNode:
		c.walk(n.List, parent, why, out)
		c.walk(n.ElseList, parent, why, out)
	}
}

func (c *cascade) walkEach(nodes []htt.Node, parent WhiteSpace, why UnknownCause, out computed) {
	for _, n := range nodes {
		c.walk(n, parent, why, out)
	}
}

// rawTextElements hold content the HTML parser does not parse as markup;
// noscript is one when scripting is on.
var rawTextElements = map[string]bool{
	"script": true, "style": true, "textarea": true, "title": true, "xmp": true, "iframe": true,
	"noembed": true, "noframes": true, "plaintext": true, "noscript": true,
}

// replacedElements are atomic inline boxes when the cascade leaves them
// inline.
var replacedElements = map[string]bool{
	"img": true, "video": true, "audio": true, "iframe": true, "embed": true, "object": true,
	"canvas": true, "input": true, "select": true, "textarea": true, "meter": true, "progress": true,
}

// classify returns the Whitespace of el, whose parent has the white-space
// parent and, when that is unknown, the cause parentCause; and, when el's
// white-space is unknown, the first of its causes (ComputeWhitespaceCauses).
func (c *cascade) classify(el *htt.HTMLElementNode, parent WhiteSpace, parentCause UnknownCause) (Whitespace, UnknownCause) {
	tag := strings.ToLower(el.TagName)
	attribute, attrCause := c.attributes(el)
	ws := Whitespace{Display: DisplayUnknown, WhiteSpace: WhiteSpaceUnknown}
	var (
		spaces []WhiteSpace
		unread bool
	)
	if attrCause == CauseNone {
		var displays []Display
		displays, spaces, unread = c.candidates(el, attribute)
		ws.Display = oneDisplay(displays, replacedElements[tag])
	}
	switch {
	case parent == WhiteSpacePreserve || parent == WhiteSpaceUnknown:
		ws.WhiteSpace = parent
		return ws, parentCause
	case rawTextElements[tag]:
		ws.WhiteSpace = WhiteSpacePreserve
	case attrCause == CauseNone:
		ws.WhiteSpace = oneWhiteSpace(spaces, parent)
	}
	if ws.WhiteSpace != WhiteSpaceUnknown {
		return ws, CauseNone
	}
	switch {
	case attrCause != CauseNone:
		return ws, attrCause
	case unread:
		return ws, CauseSheetsUnread
	}
	return ws, CauseRuleMayMatch
}

func oneDisplay(candidates []Display, replaced bool) Display {
	result := DisplayUnknown
	for i, d := range candidates {
		if d == DisplayInline && replaced {
			d = DisplayAtomic
		}
		if d == DisplayUnknown || (i > 0 && d != result) {
			return DisplayUnknown
		}
		result = d
	}
	return result
}

func oneWhiteSpace(candidates []WhiteSpace, parent WhiteSpace) WhiteSpace {
	result := WhiteSpaceUnknown
	for i, w := range candidates {
		if w == whiteSpaceInherit {
			w = parent
		}
		if w == WhiteSpaceUnknown || (i > 0 && w != result) {
			return WhiteSpaceUnknown
		}
		result = w
	}
	return result
}

// attributes returns the declarations of el's style attribute, and, when el
// is opaque, why (CauseStyleMayChange, or CauseNoPackage for a class or
// id): its attributes may change its style in ways the
// cascade cannot follow. That is a style attribute holding an action, an
// attribute whose name is an action, or an action in attribute position
// (which may write a style attribute), or a class or id when the author
// CSS is not known to be all of it. A class or id whose value is an
// action, or that sits in a template branch, is not opaque: the selector
// matcher answers Maybe for the class, id and attribute selectors it
// could match, so it makes white-space unknown only when a rule
// declaring white-space (or all) has such a selector, and a class no
// white-space-declaring rule can match is harmless.
func (c *cascade) attributes(el *htt.HTMLElementNode) ([]cssDeclaration, UnknownCause) {
	style, named, opaque := scanAttributes(el)
	switch {
	case opaque:
		return nil, CauseStyleMayChange
	case named && !c.authorVisible:
		return nil, CauseNoPackage
	}
	return style, CauseNone
}

// scanAttributes reads the attributes of el for attributes: the declarations
// of its style attribute, whether it has a class or id, and whether its
// attributes may change its style in ways the cascade cannot follow. It
// stops at the first attribute that makes el opaque.
func scanAttributes(el *htt.HTMLElementNode) (style []cssDeclaration, named, opaque bool) {
	for _, n := range el.Attr {
		switch n := n.(type) {
		case *htt.HTMLAttributeNode:
			if n.Namespace != "" {
				continue
			}
			name := strings.ToLower(strings.TrimSpace(staticAttrName(n)))
			switch name {
			case "":
				return nil, named, true
			case "class":
				named = named || !isStatic(n.Value) || attributeHasText(n)
			case "id":
				named = true
			case "style":
				decls, ok := styleAttributeDeclarations(n)
				if !ok {
					return nil, named, true
				}
				style = decls
			}
		case *htt.IfNode, *htt.RangeNode, *htt.WithNode:
			conditionalNamed, ok := conditionalAttributes(n)
			if !ok {
				return nil, named, true
			}
			named = named || conditionalNamed
		case *htt.CommentNode:
		default:
			return nil, named, true
		}
	}
	return style, named, false
}

// NamedElement returns the first element of tree, in source order, that has a
// class or id by the test ComputeWhitespace applies, or nil. Such an element
// is unknown unless the author CSS is known to be all of it, so a command
// can tell a file where that matters from one where it does not.
func NamedElement(tree *htt.Tree) *htt.HTMLElementNode {
	var found *htt.HTMLElementNode
	htt.WalkPath(tree, func(_ *htt.Tree, _ []htt.Node, n htt.Node) {
		el, ok := n.(*htt.HTMLElementNode)
		if !ok || found != nil {
			return
		}
		if _, named, _ := scanAttributes(el); named {
			found = el
		}
	})
	return found
}

// conditionalAttributes reports whether the attributes in the branches of n
// leave the element's style to the cascade (they may not add a style
// attribute or an attribute whose name is an action), and whether they may
// add a class or an id. A conditional hidden only changes display.
func conditionalAttributes(n htt.Node) (named, ok bool) {
	var lists []*htt.ListNode
	switch n := n.(type) {
	case *htt.IfNode:
		lists = []*htt.ListNode{n.List, n.ElseList}
	case *htt.RangeNode:
		lists = []*htt.ListNode{n.List, n.ElseList}
	case *htt.WithNode:
		lists = []*htt.ListNode{n.List, n.ElseList}
	}
	for _, list := range lists {
		if list == nil {
			continue
		}
		for _, item := range list.Nodes {
			switch item := item.(type) {
			case *htt.HTMLAttributeNode:
				switch strings.ToLower(strings.TrimSpace(staticAttrName(item))) {
				case "", "style":
					return false, false
				case "class", "id":
					named = true
				}
			case *htt.IfNode, *htt.RangeNode, *htt.WithNode:
				nestedNamed, nestedOK := conditionalAttributes(item)
				if !nestedOK {
					return false, false
				}
				named = named || nestedNamed
			case *htt.TextNode, *htt.CommentNode:
			default:
				return false, false
			}
		}
	}
	return named, true
}

func isStatic(nodes []htt.Node) bool {
	for _, n := range nodes {
		if _, ok := n.(*htt.TextNode); !ok {
			return false
		}
	}
	return true
}

// attributeHasText reports whether the static value of attr has a character
// other than whitespace and quotes.
func attributeHasText(attr *htt.HTMLAttributeNode) bool {
	for _, n := range attr.Value {
		if t, ok := n.(*htt.TextNode); ok && strings.Trim(string(t.Text), " \t\n\r\f\"'") != "" {
			return true
		}
	}
	return false
}

// styleAttributeDeclarations returns the display and white-space
// declarations of a style attribute. It reports false when a template
// action may change them: an action anywhere but in the value of a
// declaration of another property.
func styleAttributeDeclarations(attr *htt.HTMLAttributeNode) ([]cssDeclaration, bool) {
	if len(attr.Value) == 0 {
		return nil, true
	}
	if slices.ContainsFunc(attr.Value, isBranch) {
		return nil, false // its declarations may or may not be there
	}
	css := templateCSS(attr.Value)
	css.unquote()
	ast, err := csstree.Parse(css.text, csstree.ParseOptions{Context: "declarationList", Positions: true})
	if err != nil {
		return nil, false
	}
	list, ok := ast.(*csstree.DeclarationList)
	if !ok {
		return nil, false
	}
	var (
		decls  []cssDeclaration
		exempt []span
	)
	for item := list.Children.Head(); item != nil; item = item.Next {
		decl, ok := item.Data.(*csstree.Declaration)
		if !ok || decl.Loc == nil {
			continue
		}
		start, end := decl.Loc.Start.Offset, declarationEnd(css.text, decl, item.Next, len(css.text))
		colon := strings.IndexByte(css.text[start:end], ':')
		if colon < 0 {
			continue
		}
		colon += start
		prop := strings.ToLower(decl.Property)
		if !trackedProperties[prop] && !css.dynamic(start, colon) {
			exempt = append(exempt, span{colon + 1, end})
			continue
		}
		decls = append(decls, propertyDeclarations(prop, valueWords(decl), decl.Important != "", true, len(decls))...)
	}
	for _, gap := range css.gaps {
		if !within(gap, exempt) {
			return nil, false
		}
	}
	return decls, true
}

// trackedProperties are the properties whose values whitespace depends on.
// text-wrap-mode does not change the class, but an action that may set it
// may set white-space too.
var trackedProperties = map[string]bool{
	"display": true, "display-outside": true,
	"white-space": true, "white-space-collapse": true, "text-wrap-mode": true,
	"float": true, "position": true,
	"all": true,
}

func within(s span, spans []span) bool {
	for _, o := range spans {
		if o.start <= s.start && s.end <= o.end {
			return true
		}
	}
	return false
}

// candidates returns the display and white-space values el may take: the
// winner of the rules that certainly apply, then the values of the rules
// that may apply and could beat it. unread reports that a white-space
// declaration came from a rule that applies to any element (an unread
// sheet), which makes the white-space unknown.
func (c *cascade) candidates(el *htt.HTMLElementNode, attribute []cssDeclaration) (displays []Display, spaces []WhiteSpace, unread bool) {
	var applied [propertyCount][]application
	add := func(d cssDeclaration, r rank, certain bool) {
		applied[d.property] = append(applied[d.property], application{rank: r, certain: certain, value: d.value})
	}
	for _, rule := range c.rules {
		if rule.anyElement {
			for _, d := range rule.declarations {
				add(d, rule.rank(d, Specificity{}), false)
				unread = unread || d.property == propertyWhiteSpace
			}
			continue
		}
		for _, sel := range rule.selectors {
			_, trit := sel.selector.Matches(el)
			if rule.author {
				trit = c.acrossCalls(el, sel, trit)
			}
			if trit == selectors.TritNo {
				continue
			}
			for _, d := range rule.declarations {
				add(d, rule.rank(d, sel.specificity), trit == selectors.TritYes && !rule.maybe && !d.maybe)
			}
		}
	}
	for _, d := range attribute {
		add(d, rank{level: cascadeLevel(true, d.important), attribute: true, order: d.order}, true)
	}
	for _, v := range cascadeValues(applied[propertyDisplay], uint8(DisplayInline)) {
		displays = append(displays, Display(v))
	}
	// A float or an absolutely positioned box is out of flow: it is
	// blockified and taken out of the inline formatting context, which
	// none of the display classes describes. An element that is certainly
	// display: none has no box to take out of flow.
	hidden := !slices.ContainsFunc(displays, func(d Display) bool { return d != DisplayNone })
	for _, property := range []int{propertyFloat, propertyPosition} {
		if hidden {
			break
		}
		for _, v := range cascadeValues(applied[property], flowIn) {
			if v != flowIn {
				displays = append(displays, DisplayUnknown)
			}
		}
	}
	for _, v := range cascadeValues(applied[propertyWhiteSpace], uint8(whiteSpaceInherit)) {
		spaces = append(spaces, WhiteSpace(v))
	}
	return displays, spaces, unread
}

// application is a declaration that applies, or may apply, to an element.
type application struct {
	rank    rank
	certain bool
	value   uint8 // a Display or a WhiteSpace
}

// cascadeValues returns the value of the certain application that wins, or
// initial when none applies, followed by the values of the applications
// that could beat it.
func cascadeValues(applied []application, initial uint8) []uint8 {
	winner := -1
	for i, a := range applied {
		if a.certain && (winner < 0 || a.rank.beats(applied[winner].rank)) {
			winner = i
		}
	}
	values := []uint8{initial}
	if winner >= 0 {
		values[0] = applied[winner].value
	}
	for i, a := range applied {
		if i != winner && (winner < 0 || a.rank.mayBeat(applied[winner].rank)) {
			values = append(values, a.value)
		}
	}
	return values
}

const (
	levelUA = iota
	levelAuthor
	levelAuthorImportant
	levelUAImportant
)

func cascadeLevel(author, important bool) int {
	switch {
	case author && important:
		return levelAuthorImportant
	case author:
		return levelAuthor
	case important:
		return levelUAImportant
	}
	return levelUA
}

// rank is a declaration's place in the cascade.
type rank struct {
	level       int
	attribute   bool // from a style attribute
	specificity Specificity
	sheet       int // the order of style sheets is not known
	order       int
	// unknown reports that only level is known: the declaration is in a
	// @layer, or its selector is unknown.
	unknown bool
}

// beats orders certain declarations.
func (r rank) beats(o rank) bool {
	switch {
	case r.level != o.level:
		return r.level > o.level
	case r.attribute != o.attribute:
		return r.attribute
	case r.specificity != o.specificity:
		return o.specificity.less(r.specificity)
	case r.sheet != o.sheet:
		return r.sheet > o.sheet
	}
	return r.order > o.order
}

// mayBeat reports whether r could beat o: it does, or what decides is not
// known.
func (r rank) mayBeat(o rank) bool {
	switch {
	case r.level != o.level:
		return r.level > o.level
	case r.unknown || o.unknown:
		return true
	case r.attribute != o.attribute:
		return r.attribute
	case r.specificity != o.specificity:
		return o.specificity.less(r.specificity)
	case r.sheet != o.sheet:
		return true
	}
	return r.order > o.order
}

const (
	propertyDisplay = iota
	propertyWhiteSpace
	propertyFloat
	propertyPosition
	propertyCount
)

// The values of float and position declarations.
const (
	flowIn      uint8 = iota // float: none; position: static, relative, sticky
	flowOut                  // any other float; position: absolute, fixed
	flowUnknown              // a value htt cannot read
)

// cssDeclaration is a declaration of display or white-space reduced to its
// class.
type cssDeclaration struct {
	property  int
	value     uint8 // a Display, a WhiteSpace, or a flow value (float, position)
	important bool
	maybe     bool // it is in a template branch
	order     int
}

// cssRule is a style rule's selectors and its display and white-space
// declarations.
type cssRule struct {
	selectors []ruleSelector
	// anyElement reports that the selectors are unknown, so the rule may
	// match any element.
	anyElement   bool
	maybe        bool // the rule applies only under conditions: @media, a template branch, …
	author       bool
	sheet        int
	rankUnknown  bool
	declarations []cssDeclaration
}

type ruleSelector struct {
	selector    selectors.Selector
	specificity Specificity
	query       string // the selector's text, nesting resolved
	across      *acrossCalls
}

func (r cssRule) rank(d cssDeclaration, specificity Specificity) rank {
	return rank{
		level:       cascadeLevel(r.author, d.important),
		specificity: specificity,
		sheet:       r.sheet,
		order:       d.order,
		unknown:     r.rankUnknown || r.anyElement,
	}
}

// unknownDeclarations stand for CSS that may set anything, even
// !important.
func unknownDeclarations() []cssDeclaration {
	return []cssDeclaration{
		{property: propertyDisplay, value: uint8(DisplayUnknown), important: true},
		{property: propertyWhiteSpace, value: uint8(WhiteSpaceUnknown), important: true},
		{property: propertyFloat, value: flowUnknown, important: true},
		{property: propertyPosition, value: flowUnknown, important: true},
	}
}

// sheetCSS is the CSS of a <style> element, a stylesheet file or ua.css.
type sheetCSS struct {
	css cssText
	// url is the URL path of a stylesheet file, which its @import rules
	// resolve against; "" for a <style> element, whose resolve against "/".
	url string
	// conditional reports that the <style> element is in a template branch.
	conditional bool
	// outputs are the spans of template actions that print text; branches
	// are the spans of if, range and with actions.
	outputs, branches []span
}

// authorSheets returns the <style> elements of trees, each once even when
// several trees hold it, and sheets.
func authorSheets(trees []*htt.Tree, sheets []Stylesheet) []sheetCSS {
	var out []sheetCSS
	seen := make(map[token.Position]bool)
	for _, t := range trees {
		if t == nil || t.Root == nil {
			continue
		}
		filename := templateSource(t).filename
		htt.WalkPath(t, func(_ *htt.Tree, path []htt.Node, n htt.Node) {
			el, ok := n.(*htt.HTMLElementNode)
			if !ok || !strings.EqualFold(el.TagName, "style") || len(el.Children) == 0 {
				return
			}
			css := templateCSS(el.Children)
			key := token.Position{Filename: filename, Offset: int(css.base)}
			if seen[key] {
				return
			}
			seen[key] = true
			sheet := sheetCSS{css: css, conditional: slices.ContainsFunc(path, isBranch)}
			for _, child := range el.Children {
				sheet.addActions(child)
			}
			out = append(out, sheet)
		})
	}
	for _, s := range sheets {
		out = append(out, sheetCSS{css: cssText{text: s.Text}, url: s.Filename, conditional: s.Conditional})
	}
	return out
}

func isBranch(n htt.Node) bool {
	switch n.(type) {
	case *htt.IfNode, *htt.RangeNode, *htt.WithNode:
		return true
	}
	return false
}

func (s *sheetCSS) addActions(n htt.Node) {
	if l, ok := n.(*htt.ListNode); ok && l == nil {
		return
	}
	at := span{int(n.Start() - s.css.base), int(n.End() - s.css.base)}
	switch n := n.(type) {
	case *htt.TextNode, *htt.CommentNode:
	case *htt.ListNode:
		for _, c := range n.Nodes {
			s.addActions(c)
		}
	case *htt.IfNode:
		s.branches = append(s.branches, at)
		s.addActions(n.List)
		s.addActions(n.ElseList)
	case *htt.RangeNode:
		s.branches = append(s.branches, at)
		s.addActions(n.List)
		s.addActions(n.ElseList)
	case *htt.WithNode:
		s.branches = append(s.branches, at)
		s.addActions(n.List)
		s.addActions(n.ElseList)
	default:
		s.outputs = append(s.outputs, at)
	}
}

// rules returns the display and white-space rules of s. CSS that does not
// parse, an @import of a sheet not among filenames, and a printing action
// whose output may be any CSS become a rule that may set anything on any
// element.
func (s sheetCSS) rules(author bool, sheet int, filenames []string) []cssRule {
	unknown := cssRule{anyElement: true, maybe: true, author: author, sheet: sheet, declarations: unknownDeclarations()}
	c := ruleCollector{css: s.css, url: cmp.Or(s.url, "/"), author: author, sheet: sheet, branches: s.branches, filenames: filenames}
	if !c.collect(ruleContext{maybe: s.conditional}) || c.incomplete {
		return append(c.rules, unknown)
	}
	for _, out := range s.outputs {
		if !within(out, c.covered) {
			return append(c.rules, unknown)
		}
	}
	return c.rules
}

// ruleCollector reduces a style sheet to its display and white-space
// rules.
type ruleCollector struct {
	css      cssText
	url      string // the URL path @import targets resolve against
	author   bool
	sheet    int
	branches []span
	order    int
	rules    []cssRule
	// covered are the spans where a printing action's effect is known:
	// selector lists, which become unknown, and declaration values.
	covered []span
	// filenames are the stylesheet files an @import may name.
	filenames []string
	// incomplete reports an @import of a sheet not among filenames.
	incomplete bool
}

// ruleContext is what the statements of a block are inside.
type ruleContext struct {
	nesting nestingContext
	// owner is the enclosing style rule's selectors, which bare
	// declarations apply to; nil at the top level.
	owner       []ruleSelector
	anyElement  bool
	maybe       bool
	rankUnknown bool
}

func (c *ruleCollector) collect(ctx ruleContext) bool {
	sheet, ok := parseStylesheet(c.css)
	if !ok {
		return false
	}
	c.statements(sheet.Children, len(c.css.text), ctx)
	return true
}

// statements collects the rules in list, and the declarations in it when
// it is the block of a style rule or of an at-rule nested in one.
func (c *ruleCollector) statements(list *csstree.List[csstree.Node], end int, ctx ruleContext) {
	if ctx.owner != nil || ctx.anyElement {
		rule := cssRule{
			selectors:   ctx.owner,
			anyElement:  ctx.anyElement,
			maybe:       ctx.maybe || ctx.anyElement,
			author:      c.author,
			sheet:       c.sheet,
			rankUnknown: ctx.rankUnknown,
		}
		c.declarations(list, end, &rule)
		if len(rule.declarations) > 0 {
			c.rules = append(c.rules, rule)
		}
	}
	for item := list.Head(); item != nil; item = item.Next {
		switch n := item.Data.(type) {
		case *csstree.Atrule:
			name := strings.ToLower(n.Name)
			if name == "import" && !c.imports(n) {
				c.incomplete = true
				continue
			}
			if n.Block == nil || !(groupingAtRules[name] || name == "scope") {
				continue
			}
			inner := ctx
			inner.maybe = true
			inner.rankUnknown = ctx.rankUnknown || name == "layer" || name == "scope"
			c.statements(n.Block.Children, blockEnd(c.css, n.Block), inner)
		case *csstree.Rule:
			c.rule(n, ctx)
		}
	}
}

func (c *ruleCollector) rule(rule *csstree.Rule, ctx ruleContext) {
	if rule.Block == nil || rule.Block.Loc == nil || rule.Loc == nil {
		return
	}
	c.covered = append(c.covered, span{rule.Loc.Start.Offset, rule.Block.Loc.Start.Offset})
	inner := ctx
	inner.owner = nil
	list, ok := rule.Prelude.(*csstree.SelectorList)
	if !ok || list.Loc == nil || c.css.dynamic(list.Loc.Start.Offset, preludeEnd(rule)) {
		inner.anyElement = true
	}
	var resolved []string
	inner.nesting = nestingContext{}
	var head *csstree.ListItem[csstree.Node]
	if !inner.anyElement {
		head = list.Children.Head()
	}
	for item := head; item != nil; item = item.Next {
		sel, ok := item.Data.(*csstree.Selector)
		if !ok {
			inner.anyElement = true
			break
		}
		if hasPseudoElement(sel) {
			continue // styles a box other than the element's
		}
		query, _, ok := resolveSelector(sel, ctx.nesting.query)
		if !ok {
			inner.anyElement = true
			break
		}
		compiled, err := selectors.Compile(query)
		if err != nil {
			inner.anyElement = true
			break
		}
		specificity := selectorSpecificity(sel, ctx.nesting.specificity)
		inner.owner = append(inner.owner, ruleSelector{selector: compiled, specificity: specificity, query: query, across: compileAcross(query)})
		resolved = append(resolved, query)
		if inner.nesting.specificity.less(specificity) {
			inner.nesting.specificity = specificity
		}
	}
	if inner.anyElement {
		inner.owner = nil
		inner.rankUnknown = true
	} else if len(inner.owner) == 0 {
		return // only pseudo-elements
	}
	inner.nesting.query = strings.Join(resolved, ", ")
	c.statements(rule.Block.Children, blockEnd(c.css, rule.Block), inner)
}

// imports reports whether the sheet rule imports is among c.filenames:
// its target, resolved against the URL path of the importing sheet, is a
// sheet's Filename read as a URL path.
func (c *ruleCollector) imports(rule *csstree.Atrule) bool {
	ref := atImportTarget(rule)
	if ref == "" {
		return false
	}
	target, ok := resolveStylesheetURL(ref, c.url)
	if !ok {
		return false
	}
	for _, name := range c.filenames {
		if !strings.HasPrefix(name, "/") {
			name = "/" + name
		}
		if name == target {
			return true
		}
	}
	return false
}

// importTarget returns the URL an @import prelude names, or "".
func importTarget(prelude string) string {
	prelude = strings.TrimSpace(prelude)
	if rest, ok := strings.CutPrefix(strings.ToLower(prelude), "url("); ok {
		end := strings.IndexByte(rest, ')')
		if end < 0 {
			return ""
		}
		return strings.Trim(strings.TrimSpace(prelude[len("url("):len("url(")+end]), `"'`)
	}
	if prelude == "" || (prelude[0] != '"' && prelude[0] != '\'') {
		return ""
	}
	end := strings.IndexByte(prelude[1:], prelude[0])
	if end < 0 {
		return ""
	}
	return prelude[1 : 1+end]
}

// hasPseudoElement reports whether sel selects a pseudo-element.
func hasPseudoElement(sel *csstree.Selector) bool {
	for item := sel.Children.Head(); item != nil; item = item.Next {
		switch n := item.Data.(type) {
		case *csstree.PseudoElementSelector:
			return true
		case *csstree.PseudoClassSelector:
			switch strings.ToLower(n.Name) {
			case "before", "after", "first-line", "first-letter":
				return true
			}
		}
	}
	return false
}

// declarations adds the display and white-space declarations of list to
// rule.
func (c *ruleCollector) declarations(list *csstree.List[csstree.Node], end int, rule *cssRule) {
	for item := list.Head(); item != nil; item = item.Next {
		decl, ok := item.Data.(*csstree.Declaration)
		if !ok || decl.Loc == nil {
			continue
		}
		start, declEnd := decl.Loc.Start.Offset, declarationEnd(c.css.text, decl, item.Next, end)
		maybe := c.inBranch(start)
		colon := strings.IndexByte(c.css.text[start:declEnd], ':')
		if colon < 0 {
			continue
		}
		colon += start
		c.covered = append(c.covered, span{colon + 1, declEnd})
		var decls []cssDeclaration
		prop := strings.ToLower(decl.Property)
		switch {
		case c.css.dynamic(start, colon):
			decls = unknownDeclarations()
		case !trackedProperties[prop]:
			continue
		case c.css.dynamic(colon+1, declEnd):
			decls = propertyDeclarations(prop, nil, true, c.author, 0)
		default:
			decls = propertyDeclarations(prop, valueWords(decl), decl.Important != "", c.author, 0)
		}
		for _, d := range decls {
			d.maybe = maybe
			d.order = c.order
			c.order++
			rule.declarations = append(rule.declarations, d)
		}
	}
}

func (c *ruleCollector) inBranch(offset int) bool {
	for _, b := range c.branches {
		if b.start <= offset && offset < b.end {
			return true
		}
	}
	return false
}

// valueWords returns the lowercase words of decl's value, or nil when the
// value is not a list of keywords.
func valueWords(decl *csstree.Declaration) []string {
	if decl.Value == nil {
		return nil
	}
	text, err := csstree.Generate(decl.Value, csstree.GenerateOptions{})
	if err != nil || strings.ContainsAny(text, "(,/") {
		return nil
	}
	return strings.Fields(strings.ToLower(text))
}

// propertyDeclarations reduces a declaration of prop to the classes it
// sets. words nil means the value is unknown. Browsers do not implement
// display-outside, so only the UA sheet's (br, wbr) counts.
func propertyDeclarations(prop string, words []string, important, author bool, order int) []cssDeclaration {
	display := func(d Display) cssDeclaration {
		return cssDeclaration{property: propertyDisplay, value: uint8(d), important: important, order: order}
	}
	whiteSpace := func(w WhiteSpace) cssDeclaration {
		return cssDeclaration{property: propertyWhiteSpace, value: uint8(w), important: important, order: order}
	}
	flow := func(property int, v uint8) cssDeclaration {
		return cssDeclaration{property: property, value: v, important: important, order: order}
	}
	switch prop {
	case "display":
		return []cssDeclaration{display(displayValue(words))}
	case "display-outside":
		if author {
			return nil
		}
		return []cssDeclaration{display(displayOutsideValue(words))}
	case "white-space", "white-space-collapse":
		return []cssDeclaration{whiteSpace(whiteSpaceValue(words))}
	case "float":
		return []cssDeclaration{flow(propertyFloat, floatValue(words))}
	case "position":
		return []cssDeclaration{flow(propertyPosition, positionValue(words))}
	case "all":
		d, w, f := DisplayUnknown, WhiteSpaceUnknown, flowUnknown
		if len(words) == 1 {
			switch words[0] {
			case "initial", "unset":
				d, w, f = DisplayInline, WhiteSpaceCollapse, flowIn
				if words[0] == "unset" {
					w = whiteSpaceInherit
				}
			case "inherit":
				w = whiteSpaceInherit
			}
		}
		return []cssDeclaration{display(d), whiteSpace(w), flow(propertyFloat, f), flow(propertyPosition, f)}
	}
	return nil // text-wrap-mode does not change the class
}

func displayValue(words []string) Display {
	if len(words) == 0 {
		return DisplayUnknown
	}
	if len(words) == 1 {
		switch words[0] {
		case "none":
			return DisplayNone
		case "contents":
			return DisplayContents
		case "inline", "ruby", "run-in", "ruby-base", "ruby-text", "ruby-base-container", "ruby-text-container", "math", "initial", "unset":
			return DisplayInline
		case "block", "list-item", "flow-root", "flow", "table", "flex", "grid", "table-caption", "-webkit-box":
			return DisplayBlock
		case "inline-block", "inline-table", "inline-flex", "inline-grid", "-webkit-inline-box":
			return DisplayAtomic
		case "table-row-group", "table-header-group", "table-footer-group", "table-row", "table-cell", "table-column", "table-column-group":
			return DisplayTableInternal
		}
		return DisplayUnknown
	}
	var outside, inside string
	for _, w := range words {
		switch w {
		case "block", "inline", "run-in":
			outside = w
		case "flow", "flow-root", "table", "flex", "grid", "ruby":
			inside = w
		case "list-item":
		default:
			return DisplayUnknown
		}
	}
	switch outside {
	case "block":
		return DisplayBlock
	case "inline":
		if inside == "flow" || inside == "ruby" || inside == "" {
			return DisplayInline
		}
		return DisplayAtomic
	case "run-in":
		return DisplayInline
	}
	if inside == "ruby" {
		return DisplayInline
	}
	return DisplayBlock
}

func displayOutsideValue(words []string) Display {
	if len(words) != 1 {
		return DisplayUnknown
	}
	switch words[0] {
	case "newline":
		return DisplayNewline
	case "block":
		return DisplayBlock
	case "inline", "run-in", "break-opportunity", "initial", "unset":
		return DisplayInline
	}
	return DisplayUnknown
}

func whiteSpaceValue(words []string) WhiteSpace {
	if len(words) == 0 {
		return WhiteSpaceUnknown
	}
	if len(words) == 1 {
		switch words[0] {
		case "normal", "nowrap", "initial":
			return WhiteSpaceCollapse
		case "pre", "pre-wrap":
			return WhiteSpacePreserve
		case "pre-line":
			return WhiteSpacePreserveBreaks
		case "inherit", "unset":
			return whiteSpaceInherit
		}
	}
	result := WhiteSpaceCollapse
	for _, w := range words {
		switch w {
		case "preserve", "preserve-spaces", "break-spaces":
			result = WhiteSpacePreserve
		case "preserve-breaks":
			result = WhiteSpacePreserveBreaks
		case "collapse", "wrap", "nowrap":
		default:
			return WhiteSpaceUnknown
		}
	}
	return result
}

// floatValue classifies a float value. Inherit is unknown: float does not
// inherit, and the parent's value is not tracked.
func floatValue(words []string) uint8 {
	if len(words) != 1 {
		return flowUnknown
	}
	switch words[0] {
	case "none", "initial", "unset":
		return flowIn
	case "inherit":
		return flowUnknown
	}
	return flowOut // left, right, inline-start, …: every value but none floats
}

// positionValue classifies a position value.
func positionValue(words []string) uint8 {
	if len(words) != 1 {
		return flowUnknown
	}
	switch words[0] {
	case "static", "relative", "sticky", "initial", "unset":
		return flowIn
	case "absolute", "fixed":
		return flowOut
	}
	return flowUnknown
}

// acrossCalls is how a selector is matched for an element whose tree
// reaches past a define or block boundary. selectors matches in the
// template tree, where a define or block body is a detached root: its
// elements have no ancestors or siblings beyond the body, and a
// {{template}} call or {{block}} contributes no elements to its parent.
// compileAcross returns nil for a selector that depends on the element
// alone.
type acrossCalls struct {
	// compounds and combinators are an ancestor chain (only descendant
	// and child combinators, simple compounds), the subject last: it is
	// matched against the ancestors of each call site.
	compounds   []selectors.Selector
	combinators []byte
	// tree reports a selector that depends on siblings or structure
	// (+, ~, :has, :nth-child, :not with a combinator, …): it is maybe
	// for an element near a call, unless necessary, the subject compound
	// without its pseudo-classes, rules it out.
	tree         bool
	necessary    selectors.Selector
	hasNecessary bool
}

// compileAcross reads query, a complex selector with its nesting
// resolved, for acrossCalls.
func compileAcross(query string) *acrossCalls {
	if len(splitTopLevel(query, ',')) > 1 {
		return &acrossCalls{tree: true}
	}
	compounds, combinators, groups := splitSelector(query)
	if len(compounds) == 0 {
		return &acrossCalls{tree: true}
	}
	text := strings.ToLower(query)
	global := nestedCombinator(groups) || slices.ContainsFunc(globalPseudoClasses, func(p string) bool { return strings.Contains(text, p) })
	chain := !global && !slices.ContainsFunc(combinators, func(c byte) bool { return c != ' ' && c != '>' })
	if chain && len(combinators) == 0 {
		return nil
	}
	if chain {
		var a acrossCalls
		for _, compound := range compounds {
			sel, err := selectors.Compile(compound)
			if err != nil {
				chain = false
				break
			}
			a.compounds = append(a.compounds, sel)
		}
		if chain {
			a.combinators = combinators
			return &a
		}
	}
	a := acrossCalls{tree: true}
	if sel, err := selectors.Compile(withoutPseudoClasses(compounds[len(compounds)-1])); err == nil {
		a.necessary, a.hasNecessary = sel, true
	}
	return &a
}

// withoutPseudoClasses cuts compound at its first pseudo-class, outside
// brackets and escapes; what is left is a necessary condition for it.
func withoutPseudoClasses(compound string) string {
	brackets := 0
	for i := 0; i < len(compound); i++ {
		switch compound[i] {
		case '\\':
			i++
		case '[':
			brackets++
		case ']':
			brackets--
		case ':':
			if brackets == 0 {
				return cmp.Or(compound[:i], "*")
			}
		}
	}
	return compound
}

// acrossCalls corrects trit, sel's match for el in the template tree,
// for el's place in the page (segmentFrom). An ancestor chain is matched
// against the ways up from el: through each call site of a define or
// block body it is in (certain only when every site agrees; maybe for a
// body with no call site in the parse set, run from Go, uncalled or
// called from another package, or for a recursive call), with an
// ancestor that may not hold el (opened or closed in a template branch,
// or the implied html and body of a file without them) matching at most
// maybe. Any other selector that depends on the tree is maybe for an
// element of a body, of a page region holding a call, or under such an
// uncertain ancestor, which may write or move siblings and descendants
// the template tree lacks.
func (c *cascade) acrossCalls(el *htt.HTMLElementNode, sel ruleSelector, trit selectors.Trit) selectors.Trit {
	a := sel.across
	if a == nil || !a.tree && a.compounds == nil {
		return trit
	}
	seg := c.segmentFrom(callSite{node: el, parent: parentOf(el)})
	if a.tree {
		if !seg.crossed && !seg.uncertain && !c.regionHasCall(seg.root) {
			return trit
		}
		if a.hasNecessary {
			if _, t := a.necessary.Matches(el); t == selectors.TritNo {
				return selectors.TritNo
			}
		}
		return selectors.TritMaybe
	}
	if !seg.crossed && !seg.uncertain && !seg.implied {
		return trit
	}
	last := len(a.compounds) - 1
	subject := c.match(a, last, el)
	if subject == selectors.TritNo {
		return selectors.TritNo
	}
	return subject.And(c.place(a, last-1, seg, 0))
}

// compoundAt is compound i of an ancestor chain at an element.
type compoundAt struct {
	a  *acrossCalls
	i  int
	el *htt.HTMLElementNode
}

func (c *cascade) match(a *acrossCalls, i int, el *htt.HTMLElementNode) selectors.Trit {
	key := compoundAt{a, i, el}
	if t, ok := c.matches[key]; ok {
		return t
	}
	_, t := a.compounds[i].Matches(el)
	c.matches[key] = t
	return t
}

// place matches a.compounds[:i+1] with compound i at an ancestor of seg
// from start on: the first one present for a child combinator after it,
// any one for a descendant combinator.
func (c *cascade) place(a *acrossCalls, i int, seg *segment, start int) selectors.Trit {
	at := func(j int) selectors.Trit {
		t := c.match(a, i, seg.elements[j])
		if seg.maybe[j] {
			t = t.And(selectors.TritMaybe)
		}
		if t != selectors.TritNo && i > 0 {
			t = t.And(c.place(a, i-1, seg, j+1))
		}
		return t
	}
	result := selectors.TritNo
	if a.combinators[i] == '>' {
		absent := selectors.TritYes // every ancestor before j may be absent
		for j := start; j < len(seg.elements) && absent != selectors.TritNo && result != selectors.TritYes; j++ {
			result = result.Or(absent.And(at(j)))
			if !seg.maybe[j] {
				absent = selectors.TritNo
			}
			absent = absent.And(selectors.TritMaybe)
		}
		if absent != selectors.TritNo && result != selectors.TritYes {
			result = result.Or(absent.And(c.past(a, i, seg)))
		}
		return result
	}
	for j := start; j < len(seg.elements) && result != selectors.TritYes; j++ {
		result = result.Or(at(j))
	}
	if result != selectors.TritYes {
		result = result.Or(c.past(a, i, seg))
	}
	return result
}

// beyondKey is compound i of an ancestor chain placed past a boundary of
// the body named name.
type beyondKey struct {
	a    *acrossCalls
	i    int
	name string
}

// past is place past seg's end: nothing past a tree root; past a body
// boundary, place over the ways up from each of the body's call sites,
// yes or no only when they all agree, maybe with none, or for a call
// the walk is already in (recursion).
func (c *cascade) past(a *acrossCalls, i int, seg *segment) selectors.Trit {
	if !seg.crossed {
		return selectors.TritNo
	}
	key := beyondKey{a, i, seg.boundary}
	if t, ok := c.beyond[key]; ok {
		return t
	}
	c.beyond[key] = selectors.TritMaybe // in progress: a recursive call is maybe
	sites := c.sites[seg.boundary]
	result := selectors.TritMaybe
	for k, site := range sites {
		t := c.place(a, i, c.segmentFrom(site), 0)
		switch {
		case k == 0:
			result = t
		case t != result:
			result = selectors.TritMaybe
		}
		if result == selectors.TritMaybe {
			break
		}
	}
	c.beyond[key] = result
	return result
}

// callSite is a node and its parent where the template tree records none
// (a {{block}}, a detached root, stands where it is written): the start
// of a way up.
type callSite struct {
	node, parent htt.Node
}

// segment is the way up from a node to the first define or block
// boundary or the tree root: its ancestors, nearest first. maybe[j]
// reports an ancestor that may not hold the node: one the source leaves
// unclosed (its end tag in a branch, or missing), one opened in a branch
// before the node and left open there, or the implied html and body of a
// file without them.
type segment struct {
	elements  []*htt.HTMLElementNode
	maybe     []bool
	crossed   bool   // the segment ends at a body boundary
	boundary  string // that body's name
	uncertain bool   // a maybe ancestor other than an implied one
	implied   bool   // an implied html or body ends it
	root      htt.Node
}

func (c *cascade) segmentFrom(start callSite) *segment {
	if seg, ok := c.segments[start]; ok {
		return seg
	}
	seg := &segment{root: start.node}
	add := func(el *htt.HTMLElementNode, maybe bool) {
		seg.elements = append(seg.elements, el)
		seg.maybe = append(seg.maybe, maybe)
	}
	child := start.node
	for p := start.parent; p != nil; child, p = p, parentOf(p) {
		seg.root = p
		for _, el := range leakedBefore(p, child) {
			add(el, true)
			seg.uncertain = true
		}
		switch p := p.(type) {
		case *htt.HTMLElementNode:
			open := !p.Closed && !p.Void
			add(p, open)
			seg.uncertain = seg.uncertain || open
		case *htt.DefineNode:
			seg.crossed, seg.boundary = true, p.Name
		case *htt.BlockNode:
			seg.crossed, seg.boundary = true, p.Name
		}
		if seg.crossed {
			break
		}
	}
	if !seg.crossed {
		for _, tag := range []string{"body", "html"} {
			if !c.fileHasElement(seg.root, tag) {
				add(c.impliedElement(tag), true)
				seg.implied = true
			}
		}
	}
	c.segments[start] = seg
	return seg
}

// leakedBefore returns the elements a template branch before child in
// container's children leaves open, nearest first: the browser keeps
// them open past the branch when it renders, so they may hold child.
func leakedBefore(container, child htt.Node) []*htt.HTMLElementNode {
	var children []htt.Node
	switch p := container.(type) {
	case *htt.HTMLElementNode:
		children = p.Children
	case *htt.ListNode:
		children = p.Nodes
	case *htt.HTMLDocumentFragmentNode:
		children = p.Children
	default:
		return nil
	}
	var leaked []*htt.HTMLElementNode
	for _, n := range children {
		if n == child {
			break
		}
		if b := branchList(n); b != nil {
			leakedIn(&leaked, []htt.Node{b.List, b.ElseList})
		}
	}
	slices.Reverse(leaked)
	return leaked
}

// leakedIn adds the elements nodes leave open, in source order.
func leakedIn(out *[]*htt.HTMLElementNode, nodes []htt.Node) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *htt.ListNode:
			if n != nil {
				leakedIn(out, n.Nodes)
			}
		case *htt.HTMLDocumentFragmentNode:
			leakedIn(out, n.Children)
		case *htt.HTMLElementNode:
			if !n.Closed && !n.Void {
				*out = append(*out, n)
				leakedIn(out, n.Children)
			}
		case *htt.IfNode, *htt.WithNode, *htt.RangeNode:
			b := branchList(n)
			leakedIn(out, []htt.Node{b.List, b.ElseList})
		}
	}
}

func branchList(n htt.Node) *htt.BranchNode {
	switch n := n.(type) {
	case *htt.IfNode:
		return &n.BranchNode
	case *htt.WithNode:
		return &n.BranchNode
	case *htt.RangeNode:
		return &n.BranchNode
	}
	return nil
}

// fileHasElement reports whether the file whose root is root has an
// element named tag, in a define body too.
func (c *cascade) fileHasElement(root htt.Node, tag string) bool {
	tags, ok := c.fileHas[root]
	if !ok {
		tags = make(map[string]bool)
		if list, isList := root.(*htt.ListNode); isList {
			htt.Walk(&htt.Tree{Root: list}, func(_ *htt.Tree, n htt.Node) {
				if el, isEl := n.(*htt.HTMLElementNode); isEl {
					tags[strings.ToLower(el.TagName)] = true
				}
			})
		}
		c.fileHas[root] = tags
	}
	return tags[tag]
}

// impliedElement is the html or body element the browser implies around
// a file without one; it has no attributes.
func (c *cascade) impliedElement(tag string) *htt.HTMLElementNode {
	if el, ok := c.implied[tag]; ok {
		return el
	}
	el := &htt.HTMLElementNode{TagName: tag, Closed: true}
	c.implied[tag] = el
	return el
}

func parentOf(n htt.Node) htt.Node {
	if p, ok := n.(interface{ Parent() htt.Node }); ok {
		return p.Parent()
	}
	return nil
}

// regionHasCall reports whether root, the top of a tree, holds a
// {{template}} call or {{block}} outside define bodies.
func (c *cascade) regionHasCall(root htt.Node) bool {
	if root == nil {
		return false
	}
	if found, ok := c.regionCalls[root]; ok {
		return found
	}
	if c.regionCalls == nil {
		c.regionCalls = make(map[htt.Node]bool)
	}
	found := false
	walkCallSites(root, nil, func(string, htt.Node, htt.Node) { found = true }, false)
	c.regionCalls[root] = found
	return found
}

// callSites maps each name to the nodes holding the {{template}} calls
// and {{block}}s of that name in trees.
func callSites(trees []*htt.Tree) map[string][]callSite {
	sites := make(map[string][]callSite)
	seen := make(map[*htt.ListNode]bool)
	for _, t := range trees {
		if t == nil || t.Root == nil || seen[t.Root] {
			continue
		}
		seen[t.Root] = true
		walkCallSites(t.Root, nil, func(name string, call, parent htt.Node) {
			sites[name] = append(sites[name], callSite{node: call, parent: parent})
		}, true)
	}
	return sites
}

// walkCallSites calls fn with each {{template}} call and {{block}} under
// n, whose parent is parent, and the node holding it; into define bodies
// only when defines.
func walkCallSites(n, parent htt.Node, fn func(name string, call, parent htt.Node), defines bool) {
	each := func(nodes []htt.Node) {
		for _, child := range nodes {
			walkCallSites(child, n, fn, defines)
		}
	}
	switch n := n.(type) {
	case *htt.ListNode:
		if n != nil {
			each(n.Nodes)
		}
	case *htt.HTMLDocumentFragmentNode:
		each(n.Children)
	case *htt.HTMLElementNode:
		each(n.Attr)
		each(n.Children)
	case *htt.HTMLAttributeNode:
		each(n.Key)
		each(n.Value)
	case *htt.IfNode:
		each([]htt.Node{n.List, n.ElseList})
	case *htt.RangeNode:
		each([]htt.Node{n.List, n.ElseList})
	case *htt.WithNode:
		each([]htt.Node{n.List, n.ElseList})
	case *htt.TemplateNode:
		fn(n.Name, n, parent)
	case *htt.BlockNode:
		fn(n.Name, n, parent)
		if defines {
			each([]htt.Node{n.Body})
		}
	case *htt.DefineNode:
		if defines {
			each([]htt.Node{n.Body})
		}
	}
}
