package format

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"
)

// emitter reindents a template (v2 spec §3 items 1–6, 8, 9). It writes
// the source as it is except for the whitespace of a run it may edit
// that holds a line break: the run keeps its line breaks, drops the
// spaces and tabs before them, and ends in one tab per depth level, and
// for an action token, which never renders, whose printed form
// (printToken) replaces it. Outside actions it never joins or splits a
// line and never edits a token: every byte it writes that is not such a
// tab or part of a printed action is copied from the source, so tokens
// (trim markers, tag names, void slashes, attribute values) and runs the
// browser renders exactly are as written by construction.
//
// Which runs it may edit comes from the classifier (classify): a run
// the browser collapses (runCollapse), where two or
// more blank lines also become one; a pre-line run (runPreserveBreaks),
// whose line breaks are all kept; and a run a trim marker removes
// (runTrimmed), treated as a collapsed one. A run without a line break
// is never touched, so a run's kind (empty, spaces, line breaks) never
// changes. Whitespace between attributes inside a start tag is
// reindented too.
//
// Depth follows the source's tag structure (§3.3): define bodies at 0;
// branch bodies one deeper than their keywords; element children one
// deeper than the element, except that html adds no depth; optional end
// tags are implied (impliedEnd); an unclosed element closes where its
// parent does; a branch body's depth change ends at its {{end}}.
// Actions, template calls and blocks are transparent; a define is at
// column 0 wherever it sits. A child list with a line left as written
// for want of its white-space is as written whole, subtree included
// (list), and a multi-line comment's continuation lines move with its
// first line (shiftComment).
type emitter struct {
	src             string
	base            lex.Pos // the position of src[0]
	cls             classes
	opaque          map[htt.Node]bool
	asWrittenDefine map[*htt.DefineNode]Reason       // define bodies left as written, and why
	verbatim        [][2]int                         // source spans never edited: muxt:fmt regions
	frozenBranches  map[*htt.BranchNode]*frozenCause // memo of frozenBranch
	left, right     string                           // the template delimiters
	actions         []*actionToken                   // in source order (collectActions)
	printed         []*actionToken                   // the actions not left as written
	unread          bool                             // an action collectActions could not find in src (errActionUnread)
	unprinted       []string                         // names of the defines, blocks and template calls collectActions did not find a token for
	renames         map[string]string                // name → canonical name, for the names planRenames changes
	edits           []edit
	regions         []keptSpan // what the emitter left as written, in the order it came to them
}

// edit replaces src[start:end], a whitespace run, with text, or, when
// action is set, an action token with its printed form.
type edit struct {
	start, end int
	text       string
	action     *actionToken
}

// openOptional is an element whose end tag the source leaves out and
// the HTML parser may imply (impliedEnd), with the depth it sits at.
type openOptional struct {
	tag   string
	depth int
}

// newEmitter returns the emitter of root, whose source is src starting
// at position base, written with the delimiters left and right.
func newEmitter(src string, base lex.Pos, root *htt.ListNode, left, right string, cls classes, asWritten map[*htt.DefineNode]Reason, dir *directives, names nameRule) *emitter {
	e := &emitter{
		src:             src,
		base:            base,
		cls:             cls,
		opaque:          make(map[htt.Node]bool, len(cls.opaque)),
		asWrittenDefine: asWritten,
		frozenBranches:  make(map[*htt.BranchNode]*frozenCause),
		left:            left,
		right:           right,
	}
	for _, n := range cls.opaque {
		e.opaque[n] = true
	}
	if dir != nil {
		for _, s := range dir.spans() {
			e.verbatim = append(e.verbatim, [2]int{s.from - int(base), s.end - int(base)})
			// A directive on one line leaves no line a change could move.
			if strings.Contains(src[s.start-int(base):s.end-int(base)], "\n") {
				e.regions = append(e.regions, keptSpan{start: s.start - int(base), end: s.end - int(base), reason: ReasonDirective, verb: s.verb})
			}
		}
	}
	e.collectActions(root, left, right)
	for _, tok := range e.actions {
		if !tok.asWritten {
			e.printed = append(e.printed, tok)
		}
	}
	e.planRenames(root, names)
	return e
}

// emit returns the source of root with its edits applied. The edits
// cover disjoint runs by construction; an overlap is a formatter bug,
// reported as an error rather than written.
func (e *emitter) emit(root *htt.ListNode) (string, error) {
	// Nothing closes the root: its last run is the end of the file,
	// whose last line is kept as written (closeDepth -1).
	e.list(root, root.Nodes, 0, -1, nil, false, false)
	return e.apply()
}

// apply returns the source with the edits recorded so far and the
// printed actions applied. An action's continuation lines take the
// indentation its first line has in the output.
func (e *emitter) apply() (string, error) {
	if e.unread {
		return "", errActionUnread
	}
	for _, tok := range e.printed {
		e.edits = append(e.edits, edit{start: tok.start, end: tok.end, action: tok})
	}
	slices.SortStableFunc(e.edits, func(a, b edit) int { return a.start - b.start })
	var b strings.Builder
	b.Grow(len(e.src))
	at := 0
	for _, ed := range e.edits {
		if ed.start < at {
			return "", fmt.Errorf("%w: offset %d", errOverlappingEdits, int(e.base)+ed.start)
		}
		if e.inVerbatim(ed.start) {
			continue
		}
		b.WriteString(e.src[at:ed.start])
		if ed.action != nil {
			indent, lineStart := lineIndent(b.String())
			b.WriteString(e.printToken(ed.action, e.left, e.right, indent, lineStart))
		} else {
			b.WriteString(ed.text)
		}
		at = ed.end
	}
	b.WriteString(e.src[at:])
	return b.String(), nil
}

// errOverlappingEdits is the error emit returns when two of its edits
// overlap.
var errOverlappingEdits = errors.New("format: overlapping whitespace edits")

func (e *emitter) inVerbatim(offset int) bool {
	for _, span := range e.verbatim {
		if span[0] <= offset && offset < span[1] {
			return true
		}
	}
	return false
}

// list walks the child list key, whose items sit at depth and whose
// last run is followed by what closes the list at closeDepth (an end
// tag, {{else}}, {{end}}); closeDepth is -1 when nothing does. open are
// the unclosed elements with optional end tags whose content continues
// in this list, innermost last. frozen reports that the list is inside
// a subtree left as written, where nothing is edited; closeAsWritten
// that the run before what closes it is as written (a multi-line
// {{else}} or {{end}}).
//
// A list whose white-space the formatter cannot tell is all or nothing
// (frozenList): when one of its lines must stay as written for that
// reason, every run that starts a line of it does, trimmed and
// collapsing ones included, and so does the whole subtree of each of
// its items. What closes the list still lands at its depth. A branch
// whose body is so frozen is as written whole, keyword lines included
// (frozenBranch); its siblings reindent. An item left whole by nature
// (leftWhole: pre, script, a custom element, an action or opener left
// as written over several lines) is an island: its first line is as
// written and its siblings reindent. A {{define}} is a top-level declaration wherever it sits:
// its opener, body and {{end}} are at column 0 whatever list it is in.
func (e *emitter) list(key htt.Node, children []htt.Node, depth, closeDepth int, open []openOptional, frozen, closeAsWritten bool) {
	items, _ := splitChildren(children)
	var cause *frozenCause
	if !frozen {
		cause = e.frozenList(key, items)
	}
	own := cause != nil
	if own {
		// Before the items: of spans that start together the first
		// recorded is the region, and an item's own comes after.
		also := e.alsoSiblings(cause)
		var keeps []extent
		if also == AlsoSiblings {
			keeps = e.siblingRuns(cause.items)
		}
		e.keepFrozen(cause, also, keeps)
	}
	if !frozen && !own && e.cls.preserved[key] && e.keepsLineStart(key, items) {
		// Its call sites keep every run as written, so nothing needs
		// freezing, but the body is left as written all the same.
		span := e.ownerSpan(key)
		e.keep(span.Start(), span.End(), e.cls.why[key], AlsoNone)
	}
	for i, item := range items {
		if el, ok := item.(*htt.HTMLElementNode); ok {
			depth, open = impliedEnds(strings.ToLower(el.TagName), depth, open)
		}
		d := depth
		_, define := item.(*htt.DefineNode)
		if define {
			d = 0
		}
		sub := frozen || own
		island := e.leftWhole(key, i, item, d)
		if b := branchOf(item); b != nil && !sub {
			if c := e.frozenBranch(b); c != nil {
				island, sub = true, true
				also := e.alsoBranch(c, b)
				var keeps []extent
				if also == AlsoBranch {
					keeps = []extent{{int(b.Start() - e.base), int(b.End() - e.base)}}
				}
				e.keepFrozen(c, also, keeps)
			}
		}
		if !island && (define || !frozen && !own) {
			if g, ok := e.cls.gaps[gapKey{key, i}]; ok {
				e.reindent(g, d)
				if c, ok := item.(*htt.CommentNode); ok {
					e.shiftComment(c, g, d)
				}
			}
		}
		if _, text := item.(*htt.TextNode); text && sub {
			continue
		}
		e.item(item, d, closeDepth, open, sub && !define, frozen || closeAsWritten)
	}
	if !frozen && !closeAsWritten {
		e.gap(key, len(items), closeDepth)
	}
}

// frozenCause is what freezes a list: where it is in the source, and why.
type frozenCause struct {
	start, end lex.Pos
	blame      blame
	// element reports that an unsure element's content freezes the list,
	// not the list's own runs; items are then the list's items.
	element bool
	items   []htt.Node
}

// frozenList returns what freezes the list key, or nil when nothing
// does. A line of the list must stay as written because the formatter
// cannot tell its white-space (cls.unsure): a preserved run starting a
// line of a list whose white-space is unknown, or an unsure element
// whose content spans lines, wherever it starts. A line break inside its
// start tag does not count: white-space between attributes is never
// rendered. Defines do not count: they are not part of the list's layout.
func (e *emitter) frozenList(key htt.Node, items []htt.Node) *frozenCause {
	unsure := e.cls.unsure[key]
	for _, item := range items {
		if el, ok := item.(*htt.HTMLElementNode); ok && e.cls.unsure[el] && e.spansLines(el.AttrEnd, elementEnd(el)) {
			if owner, ok := e.cls.owner[key]; ok && callSiteReason(e.cls.why[key].reason) {
				// The call site, not the element, leaves the body as
				// written: the define is the one region, whatever its
				// first element's own reason is.
				return &frozenCause{start: owner.Start(), end: owner.End(), blame: e.cls.why[key]}
			}
			return &frozenCause{start: el.Start(), end: elementEnd(el), blame: e.cls.why[el], element: true, items: items}
		}
	}
	if !unsure {
		return nil
	}
	if !e.keepsLineStart(key, items) {
		return nil
	}
	span := e.ownerSpan(key)
	return &frozenCause{start: span.Start(), end: span.End(), blame: e.cls.why[key]}
}

// ownerSpan is the node a list whose own white-space is unknown or kept
// is left as written in: the define or block whose body it is, else the
// list.
func (e *emitter) ownerSpan(key htt.Node) htt.Node {
	if owner, ok := e.cls.owner[key]; ok {
		return owner
	}
	return key
}

// keepsLineStart reports whether a preserved run of the list key starts a
// line: a line whose indentation stays as written.
func (e *emitter) keepsLineStart(key htt.Node, items []htt.Node) bool {
	for i := range len(items) + 1 {
		if g, ok := e.cls.gaps[gapKey{key, i}]; ok && g.class == runPreserved && startsLine(g) {
			return true
		}
	}
	for _, item := range items {
		if text, ok := item.(*htt.TextNode); ok {
			for _, r := range e.cls.runs[text] {
				if r.class == runPreserved && startsLine(r) {
					return true
				}
			}
		}
	}
	return false
}

// frozenBranch returns what freezes one of b's bodies, through a chained
// {{else if}} (frozenBody), or nil. A frozen branch freezes the branch
// bodies around it, up to the nearest element, define or block body,
// where it is an island.
func (e *emitter) frozenBranch(b *htt.BranchNode) *frozenCause {
	if frozen, ok := e.frozenBranches[b]; ok {
		return frozen
	}
	frozen := e.frozenBody(b.List)
	if frozen == nil && b.ElseList != nil {
		if chain := b.ElseChain(); chain != nil {
			frozen = e.frozenBranch(chain)
		} else {
			frozen = e.frozenBody(b.ElseList)
		}
	}
	e.frozenBranches[b] = frozen
	return frozen
}

// frozenBody returns what freezes body, a branch's list: a frozen list
// (frozenList) or a frozen branch it holds, or nil.
func (e *emitter) frozenBody(body *htt.ListNode) *frozenCause {
	if body == nil {
		return nil
	}
	items := listItems(body)
	if c := e.frozenList(body, items); c != nil {
		return c
	}
	for _, item := range items {
		if b := branchOf(item); b != nil {
			if c := e.frozenBranch(b); c != nil {
				return c
			}
		}
	}
	return nil
}

// startsLine reports whether run g holds a line break, so that what
// follows it starts a line.
func startsLine(g gap) bool {
	return g.text != nil && afterLastBreak(g.text.Text[g.start:g.end]) >= 0
}

func (e *emitter) gap(key htt.Node, i, depth int) {
	if g, ok := e.cls.gaps[gapKey{key, i}]; ok {
		e.reindent(g, depth)
	}
}

// item walks n at depth. after is the depth of what follows the list n
// is in, where an unclosed element's content ends. frozen reports that
// n's subtree is left as written; afterAsWritten that the run before
// what follows the list n is in is as written, which an unclosed
// element's content shares.
func (e *emitter) item(n htt.Node, depth, after int, open []openOptional, frozen, afterAsWritten bool) {
	switch n := n.(type) {
	case *htt.TextNode:
		for _, r := range e.cls.runs[n] {
			e.reindent(r, depth)
		}
	case *htt.HTMLElementNode:
		e.element(n, depth, after, open, frozen, afterAsWritten)
	case *htt.IfNode:
		e.branch(&n.BranchNode, depth, frozen)
	case *htt.WithNode:
		e.branch(&n.BranchNode, depth, frozen)
	case *htt.RangeNode:
		e.branch(&n.BranchNode, depth, frozen)
	case *htt.DefineNode:
		if n.Body == nil {
			return
		}
		if why := e.asWrittenDefine[n]; why != ReasonNone {
			// Only a define with a line to reindent is a region: leftWhole
			// is the same test.
			if e.spansLines(n.Start(), n.End()) {
				e.keep(n.Start(), n.End(), blame{reason: why, at: noPlace}, AlsoNone)
			}
			return
		}
		e.list(n.Body, n.Body.Nodes, 0, 0, nil, false, false)
	case *htt.BlockNode:
		if n.Body != nil {
			e.list(n.Body, n.Body.Nodes, depth, depth, nil, frozen, false)
		}
	}
}

// branch walks b's body and else list one level deeper than its
// keywords. A chained {{else if}} is a keyword of b, so the branch it
// opens sits at b's depth. frozen reports that b is left as written. An
// {{else}} or {{end}} spanning lines keeps the run before it as
// written, like a multi-line action (leftWhole).
func (e *emitter) branch(b *htt.BranchNode, depth int, frozen bool) {
	if b.List == nil {
		return
	}
	chain := b.ElseChain()
	last := b.List
	if b.ElseList != nil {
		last = b.ElseList
	}
	endSpans := chain == nil && e.spansLines(last.End(), b.End())
	if b.ElseList == nil {
		e.list(b.List, b.List.Nodes, depth+1, depth, nil, frozen, endSpans)
		return
	}
	elseEnd := b.ElseList.Start()
	if chain != nil && chain.List != nil {
		elseEnd = chain.List.Start()
	}
	e.list(b.List, b.List.Nodes, depth+1, depth, nil, frozen, e.spansLines(b.List.End(), elseEnd))
	inner := depth + 1
	if chain != nil {
		inner = depth
	}
	e.list(b.ElseList, b.ElseList.Nodes, inner, depth, nil, frozen, endSpans)
}

func (e *emitter) element(el *htt.HTMLElementNode, depth, after int, open []openOptional, frozen, afterAsWritten bool) {
	if e.opaque[el] {
		// As written (spec §3 item 4). The start tag is as written too
		// when the content spans lines, so the element keeps its own
		// columns; a tag that only wraps its attributes is reindented
		// like any other, since nothing between attributes is rendered.
		if !frozen {
			if e.spansLines(el.AttrEnd, elementEnd(el)) {
				e.keep(el.Start(), elementEnd(el), e.cls.why[el], AlsoNone)
			} else {
				e.startTag(el, depth)
			}
		}
		return
	}
	if !frozen {
		e.startTag(el, depth)
	}
	if el.Void {
		return
	}
	tag := strings.ToLower(el.TagName)
	inner := depth + 1
	if tag == "html" {
		inner = depth
	}
	if el.Closed {
		e.list(el, el.Children, inner, depth, nil, frozen, false)
		return
	}
	// The content of an unclosed element runs to its parent's end. The
	// optional-end elements open around it stay open inside it, as far
	// as the start tags that end them reach past it (reachesPast).
	childOpen := slices.DeleteFunc(slices.Clone(open), func(o openOptional) bool {
		return !reachesPast(o.tag, tag)
	})
	if _, ok := optionalEndClosers[tag]; ok {
		childOpen = append(childOpen, openOptional{tag: tag, depth: depth})
	}
	e.list(el, el.Children, inner, after, childOpen, frozen, afterAsWritten)
}

// keep records src[start:end] as left as written for why, with what else
// the cause keeps. A span with no reason is recorded too, so a decision
// site that forgot its reason shows (TestCorpusRegionsHaveReasons).
func (e *emitter) keep(start, end lex.Pos, why blame, also Also) {
	e.regions = append(e.regions, e.kept(start, end, why, also))
}

// kept is the span src[start:end] left as written for why.
func (e *emitter) kept(start, end lex.Pos, why blame, also Also) keptSpan {
	span := keptSpan{start: int(start - e.base), end: int(end - e.base), reason: why.reason, also: also}
	if why.at != noPlace {
		span.at, span.placed = int(why.at-e.base), true
	}
	return span
}

// keepFrozen records what freezes a list as left as written, with keeps,
// the source outside it that the cause keeps as written too.
func (e *emitter) keepFrozen(c *frozenCause, also Also, keeps []extent) {
	span := e.kept(c.start, c.end, c.blame, also)
	span.keeps = keeps
	e.regions = append(e.regions, span)
}

// siblingRuns is the source of items, a frozen list's items, as runs of
// consecutive items. A define breaks a run: it is not part of the list's
// layout, so what it leaves as written is a region of its own.
func (e *emitter) siblingRuns(items []htt.Node) []extent {
	var runs []extent
	inRun := false
	for _, item := range items {
		if _, ok := item.(*htt.DefineNode); ok {
			inRun = false
			continue
		}
		end := item.End()
		if el, ok := item.(*htt.HTMLElementNode); ok {
			end = elementEnd(el)
		}
		x := extent{int(item.Start() - e.base), int(end - e.base)}
		if inRun {
			runs[len(runs)-1].end = x.end
			continue
		}
		runs, inRun = append(runs, x), true
	}
	return runs
}

// alsoSiblings is AlsoSiblings when c, an unsure element, keeps a sibling
// of its list as written that it does not share a line with: one that
// starts on a line outside the lines of c. A text sibling starts at its
// first byte that is not white space. A sibling on c's own lines had its
// line left as written anyway.
func (e *emitter) alsoSiblings(c *frozenCause) Also {
	if !c.element {
		return AlsoNone
	}
	for _, item := range c.items {
		at := item.Start()
		switch item := item.(type) {
		case *htt.DefineNode:
			continue
		case *htt.TextNode:
			at += lex.Pos(len(item.Text) - len(bytes.TrimLeft(item.Text, " \t\n\r\f")))
		}
		if at < c.start && e.spansLines(at, c.start) || at >= c.end && e.spansLines(c.end, at) {
			return AlsoSiblings
		}
	}
	return AlsoNone
}

// alsoBranch is AlsoBranch when c, an unsure element in a body of b, is
// not all of the branch's lines: b has a line outside those of c.
func (e *emitter) alsoBranch(c *frozenCause, b *htt.BranchNode) Also {
	if c.element && (e.spansLines(b.Start(), c.start) || e.spansLines(c.end, b.End())) {
		return AlsoBranch
	}
	return AlsoNone
}

// leftWhole reports whether n, item i of the list key at depth, is left
// as written over more than one line: an element the formatter does not
// reindent inside (opaque); a define body left as written; an action,
// template call or branch, define or block opener left as written
// (actionToken.asWritten) over several lines; or a {{/* */}} comment whose
// continuation lines cannot shift by its first line's change
// (shiftComment). The run before it, which starts its first line, is
// left as written too, so it keeps its own columns (spec §3 item 4). An
// element whose content fits on a line, or a define that does, has its
// line reindented; line breaks inside an element's start tag and inside
// printed actions do not count (spansLines).
func (e *emitter) leftWhole(key htt.Node, i int, n htt.Node, depth int) bool {
	switch n := n.(type) {
	case *htt.HTMLElementNode:
		return e.opaque[n] && e.spansLines(n.AttrEnd, elementEnd(n))
	case *htt.DefineNode:
		return e.asWrittenDefine[n] != ReasonNone && e.spansLines(n.Start(), n.End()) ||
			n.Body != nil && e.spansLines(n.Start(), n.Body.Start())
	case *htt.BlockNode:
		return n.Body != nil && e.spansLines(n.Start(), n.Body.Start())
	case *htt.IfNode, *htt.WithNode, *htt.RangeNode:
		b := branchOf(n)
		return b.List != nil && e.spansLines(b.Start(), b.List.Start())
	case *htt.ActionNode, *htt.TemplateNode, *htt.BreakNode, *htt.ContinueNode:
		return e.spansLines(n.Start(), n.End())
	case *htt.CommentNode:
		g, ok := e.cls.gaps[gapKey{key, i}]
		if !ok {
			return false
		}
		_, ok = e.commentShifts(n, g, depth)
		return !ok
	}
	return false
}

// shiftComment moves the continuation lines of comment c, whose first
// line run g starts, by the change reindent makes to that line at depth
// (spec §3 item 3): the old indentation at the start of each line that is
// not blank becomes the new one. The comment is never rendered; only the
// leading whitespace of its continuation lines changes, so hanging
// alignment inside it survives.
func (e *emitter) shiftComment(c *htt.CommentNode, g gap, depth int) {
	shifts, _ := e.commentShifts(c, g, depth)
	e.edits = append(e.edits, shifts...)
}

// commentShifts returns the edits shiftComment makes, and false when a
// continuation line cannot move by exactly the change: it does not start
// with the old indentation and the new one does not extend it.
func (e *emitter) commentShifts(c *htt.CommentNode, g gap, depth int) ([]edit, bool) {
	from, to := int(c.Start()-e.base), int(c.End()-e.base)
	if from < 0 || to > len(e.src) || from > to {
		return nil, true
	}
	old, indent, moved := e.indents(g, depth)
	if !moved || old == indent || !strings.Contains(e.src[from:to], "\n") {
		return nil, true
	}
	var shifts []edit
	for at := from; at < to; at++ {
		if e.src[at] != '\n' {
			continue
		}
		line := at + 1
		rest := e.src[line:to]
		if strings.Trim(lineOf(rest), " \t") == "" {
			continue // a blank line: nothing to align
		}
		switch {
		case strings.HasPrefix(rest, old):
			shifts = append(shifts, edit{start: line, end: line + len(old), text: indent})
		case strings.HasPrefix(indent, old):
			shifts = append(shifts, edit{start: line, end: line, text: indent[len(old):]})
		default:
			return nil, false
		}
	}
	return shifts, true
}

// lineOf returns s up to its first line break.
func lineOf(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// spansLines reports whether the source from start to end holds a line
// break the output keeps as written: one outside the actions the
// formatter prints. A printed action's own line breaks follow the line
// it starts on (printToken), so they do not count.
func (e *emitter) spansLines(start, end lex.Pos) bool {
	from, to := int(start-e.base), int(end-e.base)
	if from < 0 || to > len(e.src) || from > to {
		return true
	}
	at := from
	i, _ := slices.BinarySearchFunc(e.printed, from, func(t *actionToken, from int) int {
		if t.end <= from {
			return -1
		}
		return 1
	})
	for ; i < len(e.printed) && e.printed[i].start < to; i++ {
		t := e.printed[i]
		if t.start > at && strings.Contains(e.src[at:t.start], "\n") {
			return true
		}
		at = max(at, t.end)
	}
	return at < to && strings.Contains(e.src[at:to], "\n")
}

// elementEnd is the end of el's source: its end tag, or for an element
// the source leaves unclosed, its last descendant.
func elementEnd(el *htt.HTMLElementNode) lex.Pos {
	end := el.End()
	if el.Closed || el.Void {
		return end
	}
	if flat := flatten(el.Children); len(flat) > 0 {
		last := flat[len(flat)-1]
		if child, ok := last.(*htt.HTMLElementNode); ok {
			return max(end, elementEnd(child))
		}
		return max(end, last.End())
	}
	return end
}

// reindent records the edit for run g at depth (spec §3 items 2, 5, 6)
// when g holds a line break and its class lets the formatter change it.
// The run keeps its line breaks and loses the spaces and tabs before
// them (trailing whitespace and blank lines' indentation); under
// collapse, and in a trimmed run, which never renders, at most two line
// breaks are kept (one blank line). The whitespace after its last line
// break becomes depth tabs; at depth -1, the end of the file, it is
// kept as written. Every other run is left as written.
func (e *emitter) reindent(g gap, depth int) {
	if g.text == nil {
		return
	}
	run := g.text.Text[g.start:g.end]
	last := afterLastBreak(run)
	if last < 0 {
		return
	}
	var kept string
	switch g.class {
	case runTrimmed, runCollapse:
		kept = lineBreaks(run[:last], 2)
	case runPreserveBreaks:
		kept = lineBreaks(run[:last], -1)
	default:
		return
	}
	_, indent, _ := e.indents(g, depth)
	start := int(g.text.Start()-e.base) + g.start
	end := start + len(run)
	if start < 0 || end > len(e.src) || e.src[start:end] != string(run) {
		return // the text is not the source's: leave it
	}
	if text := kept + indent; text != string(run) {
		e.edits = append(e.edits, edit{start: start, end: end, text: text})
	}
}

// indents returns the indentation run g gives the line it starts, as
// written (old) and as reindent writes it at depth (indent), and whether
// reindent may change it: g holds a line break, its class lets the
// formatter change it, and its text is the source's.
func (e *emitter) indents(g gap, depth int) (old, indent string, ok bool) {
	if g.text == nil {
		return "", "", false
	}
	run := g.text.Text[g.start:g.end]
	last := afterLastBreak(run)
	if last < 0 {
		return "", "", false
	}
	old = string(run[last:])
	switch g.class {
	case runTrimmed, runCollapse, runPreserveBreaks:
	default:
		return old, old, false
	}
	start := int(g.text.Start()-e.base) + g.start
	if start < 0 || start+len(run) > len(e.src) || e.src[start:start+len(run)] != string(run) {
		return old, old, false
	}
	if depth < 0 {
		return old, old, true
	}
	return old, strings.Repeat("\t", depth), true
}

// startTag reindents the continuation lines of el's start tag (spec §3
// item 8): the whitespace after the last line break of a run between
// attributes becomes depth+1 tabs. When the source indents that line
// with tabs then spaces, the spaces are kept after the tabs (alignment).
// A > or /> on a line of its own goes at the tag's depth, without
// alignment. Runs without a line break, attribute values and the slash
// are as written. A start tag that is not a list of attributes and
// actions separated by whitespace is as written.
func (e *emitter) startTag(el *htt.HTMLElementNode, depth int) {
	from, to := int(el.AttrStart-e.base), int(el.AttrEnd-e.base)
	if from < 0 || to > len(e.src) || to <= from || e.src[to-1] != '>' {
		return
	}
	type tagRun struct {
		start, end, depth int
		close             bool // the run before > or />
	}
	var runs []tagRun
	prev := from
	for _, attr := range el.Attr {
		switch attr.(type) {
		case *htt.HTMLAttributeNode, *htt.ActionNode, *htt.TemplateNode:
		default:
			return
		}
		at, end := int(attr.Start()-e.base), int(attr.End()-e.base)
		if at < prev || end < at || end > to-1 {
			return
		}
		before := e.src[prev:at]
		if strings.Trim(before, tagWhitespace) != "" || before == "" && prev == from {
			return
		}
		runs = append(runs, tagRun{start: prev, end: at, depth: depth + 1})
		prev = end
	}
	tail := e.src[prev : to-1]
	if strings.Count(tail, "/") > 1 || strings.Trim(tail, tagWhitespace+"/") != "" {
		return
	}
	if slash := strings.IndexByte(tail, '/'); slash >= 0 {
		runs = append(runs, tagRun{start: prev, end: prev + slash, depth: depth, close: true})
	} else {
		runs = append(runs, tagRun{start: prev, end: to - 1, depth: depth, close: true})
	}
	for _, r := range runs {
		run := e.src[r.start:r.end]
		last := afterLastBreak([]byte(run))
		if last < 0 {
			continue
		}
		var align string
		if !r.close {
			align = alignment(run[last:])
		}
		e.edits = append(e.edits, edit{start: r.start, end: r.end, text: run[:last] + strings.Repeat("\t", r.depth) + align})
	}
}

// tagWhitespace is the whitespace the HTML tokenizer skips between
// attributes (CR is gone before parsing: Source).
const tagWhitespace = " \t\n\f"

// afterLastBreak returns the index after the last line break (LF) in
// run, or -1 when it has none.
func afterLastBreak(run []byte) int {
	i := bytes.LastIndexByte(run, '\n')
	if i < 0 {
		return -1
	}
	return i + 1
}

// alignment returns the spaces of indent, a continuation line's
// indentation, when it is one or more tabs followed by one or more
// spaces, and "" otherwise.
func alignment(indent string) string {
	tabs := strings.TrimLeft(indent, "\t")
	if len(tabs) == len(indent) || strings.Trim(tabs, " ") != "" {
		return ""
	}
	return tabs
}

// lineBreaks returns the line breaks (LF) of run; its other bytes are
// dropped. When limit is not negative, only the first limit breaks are
// kept.
func lineBreaks(run []byte, limit int) string {
	n := bytes.Count(run, []byte{'\n'})
	if limit >= 0 {
		n = min(n, limit)
	}
	return strings.Repeat("\n", n)
}

// impliedEnds closes the open elements a start tag named tag implies the
// end of (impliedEnd), innermost first, and returns the depth the tag
// sits at and the elements still open.
func impliedEnds(tag string, depth int, open []openOptional) (int, []openOptional) {
	for len(open) > 0 && impliedEnd(open[len(open)-1].tag, tag) {
		depth = open[len(open)-1].depth
		open = open[:len(open)-1]
	}
	return depth, open
}

// impliedEnd reports whether a start tag named start ends an open
// element named open whose end tag the source leaves out (HTML §13.1.2.4
// optional end tags; §13.2.6.4.7 "generate implied end tags" and "close
// a p element"). It is used for depth only, so it errs on simple.
func impliedEnd(open, start string) bool {
	closers, ok := optionalEndClosers[open]
	if !ok {
		return false
	}
	if open == "colgroup" {
		return start != "col" && start != "template"
	}
	return closers[start]
}

// reachesPast reports whether a start tag that implies the end of open
// (impliedEnd) still does from inside an unclosed element named passed:
// the HTML parser's loops look past it to reach open (§13.2.6.4.7). An
// li, dt or dd is reached past any element but a special one other than
// address, div and p; a p past any but a button-scope barrier; a table
// part past any but table, template and html (table scope). An option is
// ended only when it is the current node, so never.
func reachesPast(open, passed string) bool {
	switch open {
	case "li", "dt", "dd":
		return !specialTags[passed] || passed == "address" || passed == "div" || passed == "p"
	case "p":
		return !buttonScopeBarriers[passed]
	case "option":
		return false
	}
	return passed != "table" && passed != "template" && passed != "html"
}

func tagSet(tags ...string) map[string]bool {
	set := make(map[string]bool, len(tags))
	for _, t := range tags {
		set[t] = true
	}
	return set
}

var (
	cellClosers    = tagSet("td", "th", "tr", "tbody", "thead", "tfoot")
	sectionClosers = tagSet("tbody", "thead", "tfoot")
)

// optionalEndClosers are, for each element whose end tag may be left
// out, the start tags that end it. colgroup is ended by any start tag
// but col (impliedEnd).
var optionalEndClosers = map[string]map[string]bool{
	"li": tagSet("li"),
	"dt": tagSet("dt", "dd"),
	"dd": tagSet("dt", "dd"),
	"p": tagSet("address", "article", "aside", "blockquote", "center", "details", "dialog",
		"dir", "div", "dl", "fieldset", "figcaption", "figure", "footer", "form",
		"h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "hr", "listing",
		"main", "menu", "nav", "ol", "p", "plaintext", "pre", "search", "section",
		"summary", "table", "ul", "xmp", "li", "dd", "dt"),
	"option":   tagSet("option", "optgroup", "hr"),
	"tr":       tagSet("tr", "tbody", "thead", "tfoot"),
	"td":       cellClosers,
	"th":       cellClosers,
	"thead":    sectionClosers,
	"tbody":    sectionClosers,
	"tfoot":    sectionClosers,
	"colgroup": nil,
	"caption":  tagSet("caption", "col", "colgroup", "tbody", "td", "tfoot", "th", "thead", "tr"),
}
