package format

import (
	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	analysis "github.com/typelate/muxt/internal/analysis/html"
)

// blame is why an element's white-space is unknown to the formatter and,
// when the decision site knows it, where the markup that caused it is.
type blame struct {
	reason Reason
	at     lex.Pos // noPlace when the causing tag's place is not known
}

// noPlace is the at of a blame whose place is not known; 0 is a legal
// offset.
const noPlace lex.Pos = -1

// causes holds, per element the formatter writes as it is for want of its
// white-space, the first reason recorded. The analysis seeds it with the
// CSS reasons, then the formatter's own passes add theirs.
type causes map[*htt.HTMLElementNode]blame

// unsure sets the white-space of el to unknown, so the classifier writes
// it as it is, and records b unless el has a reason already: the first
// stays. An element whose white-space known CSS preserves records none;
// the classifier derives ReasonPreservedByCSS for it.
func (c causes) unsure(styles analysis.Whitespaces, el *htt.HTMLElementNode, b blame) {
	ws, ok := styles[el]
	if !ok {
		return
	}
	if _, has := c[el]; !has && ws.WhiteSpace != analysis.WhiteSpacePreserve {
		c[el] = b
	}
	ws.WhiteSpace = analysis.WhiteSpaceUnknown
	styles[el] = ws
}

// flags holds, per start offset of an element the browser may build
// differently from the template tree, why and where the markup that
// flagged it is.
type flags map[lex.Pos]blame

// add flags the element starting at start for b, unless it is flagged
// already: the first stays.
func (f flags) add(start lex.Pos, b blame) {
	if _, has := f[start]; !has {
		f[start] = b
	}
}

// reasonOf is the Reason of an analysis cause. The analysis names causes
// and the formatter words them, so the phrases live in one package.
func reasonOf(c analysis.UnknownCause) Reason {
	switch c {
	case analysis.CauseSheetsUnread:
		return ReasonSheetsUnread
	case analysis.CauseRuleMayMatch:
		return ReasonRuleMayMatch
	case analysis.CauseStyleMayChange:
		return ReasonStyleMayChange
	case analysis.CauseNoPackage:
		return ReasonNoPackage
	}
	return ReasonNone
}

// raised records b for el, whose white-space a call site's mode made more
// preserving, unless el has a reason already: the first stays.
func (c causes) raised(el *htt.HTMLElementNode, b blame) {
	if _, has := c[el]; !has {
		c[el] = b
	}
}
