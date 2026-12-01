package format

import (
	"fmt"
	"strings"
)

// Reason is why the formatter leaves a region as written. The zero value
// is no reason. Reasons are recorded where the formatter decides, and tests
// compare them as values; String is the one place the phrases a person
// reads are written.
type Reason uint8

const (
	// ReasonNone is no reason.
	ReasonNone Reason = iota
	// ReasonRawText is an element whose content the browser reads as text
	// (script, style, textarea, title, pre and the rest of that list).
	ReasonRawText
	// ReasonPreservedByCSS is an element whose white-space known CSS
	// preserves.
	ReasonPreservedByCSS
	// ReasonSheetsUnread is a stylesheet the formatter could not read or
	// parse, so any element may have any white-space.
	ReasonSheetsUnread
	// ReasonRuleMayMatch is a rule that may match and sets white-space:
	// a class that is an action, @media, @layer, a rule in a branch.
	ReasonRuleMayMatch
	// ReasonStyleMayChange is an action that may set the style attribute.
	ReasonStyleMayChange
	// ReasonNoPackage is a class or id in a file no Go package embeds.
	ReasonNoPackage
	// ReasonCustomElement is a custom element, whose styles a script may set.
	ReasonCustomElement
	// ReasonShadowHost is an element with a declarative shadow root.
	ReasonShadowHost
	// ReasonSVGText is SVG that holds text.
	ReasonSVGText
	// ReasonMathMLToken is a MathML token element.
	ReasonMathMLToken
	// ReasonMisnested is markup the browser nests differently from the
	// template tree: stray end tags, foster-parented table content,
	// reopened formatting elements.
	ReasonMisnested
	// ReasonUnreadTag is a tag the template parser could not read.
	ReasonUnreadTag
	// ReasonDirective is a muxt:fmt region; Region.Verb names the verb.
	ReasonDirective
	// ReasonSelfClose is a self-closing slash on an element that is not
	// void, which the browser ignores.
	ReasonSelfClose
	// ReasonCalledFromRawText is a define called from an attribute or raw
	// text, so its body is written as is.
	ReasonCalledFromRawText
	// ReasonCalledWhereKept is a define called where white-space is kept
	// or unknown.
	ReasonCalledWhereKept
	// ReasonHeadText is text in the head with no body element.
	ReasonHeadText
	// ReasonUnparsedMarkup is markup the template parser read as text that
	// changes how a browser tokenizes the rest of the file.
	ReasonUnparsedMarkup
	// ReasonNoElement is a file with no HTML element.
	ReasonNoElement
	// ReasonRawString is a raw string action that spans lines.
	ReasonRawString
)

// String is the phrase for r, as docs/reference/commands/fmt.md names the
// reason. It is a switch so the phrases exist nowhere else.
func (r Reason) String() string {
	switch r {
	case ReasonRawText:
		return "raw text element"
	case ReasonPreservedByCSS:
		return "white-space is preserved by CSS"
	case ReasonSheetsUnread:
		return "CSS is unknown: a stylesheet could not be read or parsed"
	case ReasonRuleMayMatch:
		return "CSS is unknown: a rule that may match sets white-space"
	case ReasonStyleMayChange:
		return "CSS is unknown: an action may set the style attribute"
	case ReasonNoPackage:
		return "CSS is unknown: class or id, and no Go package embeds the file"
	case ReasonCustomElement:
		return "custom element"
	case ReasonShadowHost:
		return "shadow host"
	case ReasonSVGText:
		return "SVG text"
	case ReasonMathMLToken:
		return "MathML token element"
	case ReasonMisnested:
		return "misnested markup"
	case ReasonUnreadTag:
		return "tag could not be read"
	case ReasonDirective:
		return "muxt:fmt"
	case ReasonSelfClose:
		return "self-closing tag is ambiguous"
	case ReasonCalledFromRawText:
		return "called from an attribute or raw text"
	case ReasonCalledWhereKept:
		return "called where white-space is kept or unknown"
	case ReasonHeadText:
		return "head text with no body element"
	case ReasonUnparsedMarkup:
		return "markup the parser cannot follow"
	case ReasonNoElement:
		return "no HTML element"
	case ReasonRawString:
		return "raw string spans lines"
	}
	return ""
}

// callSiteReason reports whether r is a reason a define's body is left as
// written: where it is called, not what its markup is.
func callSiteReason(r Reason) bool {
	return r == ReasonCalledFromRawText || r == ReasonCalledWhereKept
}

// Also says what else a region keeps as written because of the one
// element that caused it.
type Also uint8

const (
	// AlsoNone keeps nothing but the region.
	AlsoNone Also = iota
	// AlsoSiblings keeps the list of siblings the element is in.
	AlsoSiblings
	// AlsoBranch keeps the branch around the element.
	AlsoBranch
)

// Position is a line and column, 1-based, in bytes. The zero value is no
// position.
type Position struct{ Line, Col int }

// Region is a part of a source the formatter left as written although a
// line of it could have been reindented.
type Region struct {
	Line, Col int // 1-based, bytes, in the source with LF line endings
	Reason    Reason
	Verb      string   // the muxt:fmt verb as written, for ReasonDirective
	Also      Also     // what the cause keeps with it
	Cause     Position // where the markup that caused it is, when not at Line:Col; zero when unknown
}

// String is the reason, where the cause is when it is not the region's
// start, and what else is kept with it.
func (r Region) String() string {
	var b strings.Builder
	b.WriteString(r.Reason.String())
	if r.Reason == ReasonDirective && r.Verb != "" {
		b.WriteString(" " + r.Verb)
	}
	if r.Cause != (Position{}) {
		fmt.Fprintf(&b, " at %d:%d", r.Cause.Line, r.Cause.Col)
	}
	switch r.Also {
	case AlsoSiblings:
		b.WriteString("; its siblings are left as written too")
	case AlsoBranch:
		b.WriteString("; the branch around it is left as written too")
	}
	return b.String()
}
