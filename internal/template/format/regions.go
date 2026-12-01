package format

import (
	"cmp"
	"slices"
	"strings"
)

// keptSpan is a part of the source, as byte offsets, that the emitter left
// as written although a line of it could have been reindented, and why.
// Offsets, not lines, because the emitter works in them; placeRegions
// turns them into what a person reads.
type keptSpan struct {
	start, end int
	reason     Reason
	verb       string // the muxt:fmt verb as written, for ReasonDirective
	also       Also
	// at is the offset of the markup that caused the span, when it is
	// known: inside the span, or before it when the cause is an element
	// the browser keeps open into the span. A cause at the span's start
	// is not told, as the region already points there.
	at int
	// placed reports that at is known: 0 is a legal offset, so the zero
	// span is one whose cause has no place.
	placed bool
}

// placeRegions returns the regions of spans in src, in source order. A
// span inside an earlier one is dropped, so only the outermost of nested
// spans is a region, and of spans at one start the larger comes first;
// two equal spans keep the one recorded first.
func placeRegions(src string, spans []keptSpan) []Region {
	if len(spans) == 0 {
		return nil
	}
	sorted := slices.Clone(spans)
	slices.SortStableFunc(sorted, func(a, b keptSpan) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(b.end, a.end))
	})
	var regions []Region
	reach := -1
	for _, s := range sorted {
		if s.start < reach {
			continue
		}
		reach = s.end
		p := positionAt(src, s.start)
		r := Region{Line: p.Line, Col: p.Col, Reason: s.reason, Verb: s.verb, Also: s.also}
		if s.placed && s.at != s.start {
			r.Cause = positionAt(src, s.at)
		}
		regions = append(regions, r)
	}
	return regions
}

// positionAt is the line and column of the byte offset at in src.
func positionAt(src string, at int) Position {
	return Position{
		Line: 1 + strings.Count(src[:at], "\n"),
		Col:  at - (strings.LastIndexByte(src[:at], '\n') + 1) + 1,
	}
}

// collapseUnread returns the one region at 1:1 with ReasonSheetsUnread when
// any of spans, placed or inside a region of another reason, has that
// reason, and regions as they are otherwise.
// With a stylesheet unread every element of the file may have any
// white-space, so the file is left as written as a whole and a list of
// regions of that one reason would only repeat itself; what else the file
// leaves as written for another reason is not told.
func collapseUnread(spans []keptSpan, regions []Region) []Region {
	for _, s := range spans {
		if s.reason == ReasonSheetsUnread {
			return []Region{{Line: 1, Col: 1, Reason: ReasonSheetsUnread}}
		}
	}
	return regions
}

// keptWhole is the span of all of src, left as written for why, or none
// when src has no line to reindent.
func keptWhole(src string, why Reason) []keptSpan {
	if !hasLineToReindent(src) {
		return nil
	}
	return []keptSpan{{start: 0, end: len(src), reason: why}}
}

// hasLineToReindent reports whether src has a line a change could move:
// more than one, its final line break aside. A file left as written whole
// is a region only then.
func hasLineToReindent(src string) bool {
	return strings.Contains(strings.TrimRight(src, "\n"), "\n")
}
