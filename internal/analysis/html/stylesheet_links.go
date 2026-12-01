package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	"github.com/typelate/muxt/internal/css/csstree"
	"github.com/typelate/muxt/internal/diagnostic"
)

// StaticAssets is a URL prefix whose files are read from Files.
type StaticAssets struct {
	Prefix     string // "/static/"
	PathMethod string // "ReadStatic": {{.Path.ReadStatic}} and {{$.Path.ReadStatic}} print Prefix
	Files      fs.FS  // the name looked up is the URL path after Prefix
	// Directory is where Files is on disk. It names a sheet's file in the
	// place of an unread import; empty, the sheet's URL path does.
	Directory string
}

// ResolveStylesheets loads the stylesheets trees link to, and those the
// loaded sheets and <style> elements @import, through assets. unread names
// each link or import no route resolves to a file, once; it is empty when
// every sheet was read. Each sheet's Filename is its URL path. err is only a
// read failure other than fs.ErrNotExist.
//
// A link is a link element whose static rel holds the token stylesheet.
// Its href is static text, or an action that is exactly .Path.<PathMethod>
// or $.Path.<PathMethod> followed by static text; the action prints that
// route's Prefix. An href resolves against "/", an @import against the URL
// of its sheet ("/" in a <style> element). The longest matching Prefix
// serves the URL. A URL with a scheme or host, one no route serves, and
// one whose file is missing, a directory, or has a name element starting
// with "." or "_" (go:embed leaves those out) are named in unread.
//
// A sheet is Conditional unless some way to it is unconditional. A link is
// conditional in a template branch, in <template> or <noscript>, with a
// media attribute other than "" or "all", with rel alternate, or with
// disabled; an @import is conditional with a media query, supports() or
// layer after its URL, or in a conditional sheet or <style> element.
//
// Sheets are in first-reference order, a sheet before those it imports,
// which is not cascade order: ComputeWhitespace makes a tie between rules
// of different sheets uncertain (rank.mayBeat), so the order of sheets
// never decides a property.
func ResolveStylesheets(trees []*htt.Tree, assets []StaticAssets) (sheets []Stylesheet, unread []UnreadSheet, err error) {
	r := stylesheetResolver{assets: assets, loaded: make(map[string]int), reported: make(map[string]int)}
	for _, t := range trees {
		if t == nil || t.Root == nil {
			continue
		}
		htt.WalkPath(t, func(tree *htt.Tree, path []htt.Node, n htt.Node) {
			el, ok := n.(*htt.HTMLElementNode)
			if !ok || r.err != nil {
				return
			}
			switch strings.ToLower(el.TagName) {
			case "link":
				r.link(placeAt(tree, el.Start()), el, optionalPlace(path))
			case "style":
				if len(el.Children) > 0 {
					r.imports(templateCSS(el.Children), templateSource(tree), "/", optionalPlace(path) || conditionalMedia(el))
				}
			}
		})
		if r.err != nil {
			return nil, nil, r.err
		}
	}
	return r.sheets, r.unread, nil
}

// UnreadSheet is a stylesheet ResolveStylesheets could not read: one entry
// per sheet, at the first link or import that names it, in the order the
// trees are read.
type UnreadSheet struct {
	// Reference is the sheet as written for one no static assets route
	// serves, and its URL path for one a route serves.
	Reference string
	// Place is the link or import that names the sheet.
	Place diagnostic.Place
	// Served reports that a static assets route serves Reference and the
	// file is not there: muxt was told where the file is. Every other
	// unread sheet is one no run could read, such as a sheet on another
	// site.
	Served bool
	// File is where a Served sheet's file would be: its route's Directory
	// joined with the URL path after the route's Prefix. Two packages may
	// serve one URL path from different directories, so File, not
	// Reference, tells whether two missing sheets are one. It is empty
	// when the sheet is not Served or its route has no Directory.
	File string
}

// placeAt is where pos is in tree: the file the tree was read from, or the
// name it was parsed under when it has none.
func placeAt(tree *htt.Tree, pos lex.Pos) diagnostic.Place {
	p := tree.PositionAt(pos)
	return diagnostic.Place{File: cmp.Or(tree.Filepath, p.ParseName), Line: p.Line, Column: p.Column}
}

type stylesheetResolver struct {
	assets []StaticAssets
	// loaded maps each URL path read to its index in sheets, or -1 when
	// no file is there.
	loaded   map[string]int
	sheets   []Stylesheet
	unread   []UnreadSheet
	reported map[string]int // each Reference in unread to its index
	err      error
}

// unreadSheet records a sheet that could not be read, unless an earlier link
// or import named it. A later link that finds the sheet Served still marks
// the first entry Served, so whether the sheet is an error does not depend
// on the order of its links.
func (r *stylesheetResolver) unreadSheet(sheet UnreadSheet) {
	if i, ok := r.reported[sheet.Reference]; ok {
		if sheet.Served {
			r.unread[i].Served = true
			r.unread[i].File = sheet.File
		}
		return
	}
	r.reported[sheet.Reference] = len(r.unread)
	r.unread = append(r.unread, sheet)
}

// link loads the stylesheet el links to, which is at; conditional reports
// that el is somewhere the link may not apply.
func (r *stylesheetResolver) link(at diagnostic.Place, el *htt.HTMLElementNode, conditional bool) {
	var rel, href *htt.HTMLAttributeNode
	var dynamic string // what makes the link unknowable, as written
	for _, n := range el.Attr {
		switch n := n.(type) {
		case *htt.HTMLAttributeNode:
			if n.Namespace != "" {
				continue
			}
			name := staticAttrName(n)
			switch {
			case name == "":
				dynamic = cmp.Or(dynamic, written(n.Key)) // a dynamic name may be rel or href
			case strings.EqualFold(name, "rel") && rel == nil:
				rel = n
			case strings.EqualFold(name, "href") && href == nil:
				href = n
			case strings.EqualFold(name, "disabled"):
				conditional = true
			}
		case *htt.CommentNode:
		default:
			dynamic = cmp.Or(dynamic, written([]htt.Node{n})) // an action may add a rel or an href
		}
	}
	unread := func(fallback string) {
		reference := fallback
		if href != nil {
			reference = cmp.Or(written(href.Value), fallback)
		}
		r.unreadSheet(UnreadSheet{Reference: reference, Place: at})
	}
	if dynamic != "" {
		unread(dynamic)
		return
	}
	if rel == nil {
		return
	}
	relText, action, ok := attrValue(rel.Value)
	if !ok || action != nil {
		unread(written(rel.Value))
		return
	}
	if !hasToken(relText, "stylesheet") || href == nil {
		return
	}
	ref, ok := r.href(href.Value)
	if !ok {
		unread("")
		return
	}
	if ref == "" {
		return
	}
	conditional = conditional || hasToken(relText, "alternate") || conditionalMedia(el)
	r.load(ref, "/", conditional, at)
}

// written is the text of nodes as written, an attribute value without its
// quotes, on one line.
func written(nodes []htt.Node) string {
	var sb strings.Builder
	for _, n := range nodes {
		sb.WriteString(n.String())
	}
	return strings.Join(strings.Fields(unquoteAttrValue([]byte(sb.String()))), " ")
}

// href returns the URL reference an href value names.
func (r *stylesheetResolver) href(value []htt.Node) (string, bool) {
	text, action, ok := attrValue(value)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if action == nil {
		return text, true
	}
	assets, ok := r.pathMethod(action)
	if !ok {
		return "", false
	}
	return assets.Prefix + text, true
}

// pathMethod returns the route whose path method action calls.
func (r *stylesheetResolver) pathMethod(action *htt.ActionNode) (StaticAssets, bool) {
	pipe := action.Pipe
	if pipe == nil || len(pipe.Decl) > 0 {
		return StaticAssets{}, false
	}
	cmds := pipe.HeadCommands()
	if len(cmds) != 1 || len(cmds[0].Args) != 1 {
		return StaticAssets{}, false
	}
	var ident []string
	switch arg := cmds[0].Args[0].(type) {
	case *htt.FieldNode:
		ident = arg.Ident
	case *htt.VariableNode:
		if len(arg.Ident) == 0 || arg.Ident[0] != "$" {
			return StaticAssets{}, false
		}
		ident = arg.Ident[1:]
	default:
		return StaticAssets{}, false
	}
	if len(ident) != 2 || ident[0] != "Path" {
		return StaticAssets{}, false
	}
	for _, assets := range r.assets {
		if assets.PathMethod != "" && assets.PathMethod == ident[1] {
			return assets, true
		}
	}
	return StaticAssets{}, false
}

// load reads the sheet ref names, relative to base, and the sheets it
// imports. A sheet loaded before as conditional becomes unconditional
// when this way to it is, and so do the sheets it imports unconditionally.
func (r *stylesheetResolver) load(ref, base string, conditional bool, at diagnostic.Place) {
	urlPath, ok := resolveStylesheetURL(ref, base)
	if !ok {
		r.unreadSheet(UnreadSheet{Reference: ref, Place: at})
		return
	}
	if i, ok := r.loaded[urlPath]; ok {
		if i >= 0 && r.sheets[i].Conditional && !conditional {
			r.sheets[i].Conditional = false
			r.imports(cssText{text: r.sheets[i].Text}, r.sheetSource(urlPath, r.sheets[i].Text), urlPath, false)
		}
		return
	}
	r.loaded[urlPath] = -1
	text, outcome, err := r.read(urlPath)
	if err != nil {
		r.err = err
		return
	}
	switch outcome {
	case sheetNoRoute:
		r.unreadSheet(UnreadSheet{Reference: ref, Place: at})
		return
	case sheetLeftOut:
		r.unreadSheet(UnreadSheet{Reference: urlPath, Place: at})
		return
	case sheetAbsent:
		r.unreadSheet(UnreadSheet{Reference: urlPath, Place: at, Served: true, File: r.file(urlPath)})
		return
	}
	r.loaded[urlPath] = len(r.sheets)
	r.sheets = append(r.sheets, Stylesheet{Filename: urlPath, Text: text, Conditional: conditional})
	r.imports(cssText{text: text}, r.sheetSource(urlPath, text), urlPath, conditional)
}

// sheetOutcome says why a sheet was or was not read from a route.
type sheetOutcome uint8

const (
	sheetRead    sheetOutcome = iota // the file is read
	sheetNoRoute                     // no route serves the path
	sheetLeftOut                     // a route serves the path, which names a directory or a name go:embed leaves out
	sheetAbsent                      // a route serves the path and the file is not there
)

// route returns the route with the longest prefix of urlPath, or nil.
func (r *stylesheetResolver) route(urlPath string) *StaticAssets {
	var route *StaticAssets
	for i, assets := range r.assets {
		if strings.HasPrefix(urlPath, assets.Prefix) && (route == nil || len(assets.Prefix) > len(route.Prefix)) {
			route = &r.assets[i]
		}
	}
	return route
}

// read returns the file the route with the longest matching prefix serves
// at urlPath.
func (r *stylesheetResolver) read(urlPath string) (string, sheetOutcome, error) {
	route := r.route(urlPath)
	if route == nil {
		return "", sheetNoRoute, nil
	}
	name := strings.TrimPrefix(urlPath, route.Prefix)
	if name == "" || !fs.ValidPath(name) {
		return "", sheetLeftOut, nil
	}
	for element := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(element, ".") || strings.HasPrefix(element, "_") {
			return "", sheetLeftOut, nil
		}
	}
	info, err := fs.Stat(route.Files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", sheetAbsent, nil
	}
	if err != nil {
		return "", sheetRead, fmt.Errorf("reading stylesheet %s: %w", urlPath, err)
	}
	if info.IsDir() {
		return "", sheetLeftOut, nil
	}
	data, err := fs.ReadFile(route.Files, name)
	if err != nil {
		return "", sheetRead, fmt.Errorf("reading stylesheet %s: %w", urlPath, err)
	}
	return string(data), sheetRead, nil
}

// imports loads the sheets css imports; base is the URL of its sheet, and
// conditional reports that the sheet may not apply.
func (r *stylesheetResolver) imports(css cssText, from styleSource, base string, conditional bool) {
	sheet, ok := parseStylesheet(css)
	if !ok {
		return // ComputeWhitespace makes a sheet that does not parse unknown
	}
	for item := sheet.Children.Head(); item != nil && r.err == nil; item = item.Next {
		rule, ok := item.Data.(*csstree.Atrule)
		if !ok || !strings.EqualFold(rule.Name, "import") {
			continue
		}
		var at diagnostic.Place
		if rule.Loc != nil {
			p := from.position(css.pos(rule.Loc.Start.Offset))
			at = diagnostic.Place{File: p.Filename, Line: p.Line, Column: p.Column}
		}
		target, condition := atImport(rule)
		if target == "" || (rule.Loc != nil && css.dynamic(rule.Loc.Start.Offset, rule.Loc.End.Offset)) {
			r.unreadSheet(UnreadSheet{Reference: importReference(css, from, rule), Place: at})
			continue
		}
		r.load(target, base, conditional || isCondition(condition), at)
	}
}

// sheetSource is where the sheet at urlPath, whose text is text, is: its
// file under its route's Directory, or its URL path without one.
func (r *stylesheetResolver) sheetSource(urlPath, text string) styleSource {
	return styleSource{filename: cmp.Or(r.file(urlPath), urlPath), text: text}
}

// file is where the file at urlPath is under its route's Directory, or
// empty when no route serves urlPath or the route has no Directory.
func (r *stylesheetResolver) file(urlPath string) string {
	route := r.route(urlPath)
	if route == nil || route.Directory == "" {
		return ""
	}
	return filepath.Join(route.Directory, filepath.FromSlash(strings.TrimPrefix(urlPath, route.Prefix)))
}

// importReference is the sheet an @import rule in css names, as written in
// from: its URL's text with each template action as written, so that two
// imports of different actions name different sheets. The blanked css finds
// where the URL ends, since an action's text may hold a quote or a ")".
// When the rule names no URL, it is the rule as written.
func importReference(css cssText, from styleSource, rule *csstree.Atrule) string {
	if rule.Loc == nil {
		return "@import"
	}
	start, end := rule.Loc.Start.Offset, rule.Loc.End.Offset
	written := func(start, end int) string {
		return strings.Join(strings.Fields(from.slice(css.pos(start), css.pos(end))), " ")
	}
	urlStart, urlEnd := importURLSpan(css.text, min(start+len("@import"), end), end)
	return cmp.Or(written(urlStart, urlEnd), written(start, end), "@import")
}

// importURLSpan returns where the URL is in text[start:end], the prelude of
// an @import rule and its ";": inside the quotes of a string or url(), or
// the whole prelude when it begins with neither.
func importURLSpan(text string, start, end int) (urlStart, urlEnd int) {
	start, end = trimCSSSpace(text, start, end)
	prelude := text[start:end]
	switch {
	case prelude == "":
		return start, end
	case prelude[0] == '"' || prelude[0] == '\'':
		if i := strings.IndexByte(prelude[1:], prelude[0]); i >= 0 {
			return start + 1, start + 1 + i
		}
		return start + 1, end
	case len(prelude) >= len("url(") && strings.EqualFold(prelude[:len("url(")], "url("):
		inner := len(prelude)
		if i := strings.IndexByte(prelude, ')'); i >= 0 {
			inner = i
		}
		urlStart, urlEnd = trimCSSSpace(text, start+len("url("), start+inner)
		if quoted := text[urlStart:urlEnd]; len(quoted) >= 2 && (quoted[0] == '"' || quoted[0] == '\'') && quoted[len(quoted)-1] == quoted[0] {
			return urlStart + 1, urlEnd - 1
		}
		return urlStart, urlEnd
	}
	if prelude[len(prelude)-1] == ';' {
		return trimCSSSpace(text, start, end-1)
	}
	return start, end
}

// trimCSSSpace returns start and end moved past the white space at either
// end of text[start:end].
func trimCSSSpace(text string, start, end int) (int, int) {
	for start < end && isASCIIWhitespace(rune(text[start])) {
		start++
	}
	for end > start && isASCIIWhitespace(rune(text[end-1])) {
		end--
	}
	return start, end
}

// atImportTarget returns the URL an @import rule names, or "".
func atImportTarget(rule *csstree.Atrule) string {
	target, _ := atImport(rule)
	return target
}

// atImport returns the URL an @import rule names, or "", and the rest of
// its prelude: the layer, supports() and media query conditions.
func atImport(rule *csstree.Atrule) (target, condition string) {
	if rule.Prelude == nil {
		return "", ""
	}
	prelude, err := csstree.Generate(rule.Prelude, csstree.GenerateOptions{})
	if err != nil {
		return "", ""
	}
	target = importTarget(prelude)
	if target == "" {
		return "", ""
	}
	prelude = strings.TrimSpace(prelude)
	if strings.HasPrefix(strings.ToLower(prelude), "url(") {
		return target, prelude[strings.IndexByte(prelude, ')')+1:]
	}
	return target, prelude[1+len(target)+1:]
}

// isCondition reports whether condition, a media query list or the rest of
// an @import prelude, may not hold.
func isCondition(condition string) bool {
	condition = strings.TrimSpace(condition)
	return condition != "" && !strings.EqualFold(condition, "all")
}

// optionalPlace reports whether an element at path may not be in the
// document: it is in a template branch, or in <template> or <noscript>,
// whose content does not apply when scripting is on.
func optionalPlace(path []htt.Node) bool {
	for _, n := range path {
		if isBranch(n) {
			return true
		}
		if el, ok := n.(*htt.HTMLElementNode); ok && (strings.EqualFold(el.TagName, "template") || strings.EqualFold(el.TagName, "noscript")) {
			return true
		}
	}
	return false
}

// conditionalMedia reports whether el has a media attribute that may not
// match: one that is dynamic, or other than "" and "all".
func conditionalMedia(el *htt.HTMLElementNode) bool {
	for _, n := range el.Attr {
		attr, ok := n.(*htt.HTMLAttributeNode)
		if !ok || attr.Namespace != "" || !strings.EqualFold(staticAttrName(attr), "media") {
			continue
		}
		text, action, ok := attrValue(attr.Value)
		return !ok || action != nil || isCondition(text)
	}
	return false
}

// resolveStylesheetURL returns the URL path ref names relative to the URL
// path base. A reference with a scheme or a host is not served by the
// package.
func resolveStylesheetURL(ref, base string) (string, bool) {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" {
		return "", false
	}
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}
	return (&url.URL{Path: base}).ResolveReference(u).Path, true
}

// attrValue returns the text of an attribute value without its quotes and
// with character references decoded, and the action that leads it, if any.
// ok is false when the value holds another action.
func attrValue(value []htt.Node) (text string, action *htt.ActionNode, ok bool) {
	const actionMark = "\x00"
	var sb strings.Builder
	for _, n := range value {
		switch n := n.(type) {
		case *htt.TextNode:
			sb.Write(n.Text)
		case *htt.ActionNode:
			if action != nil {
				return "", nil, false
			}
			action = n
			sb.WriteString(actionMark)
		default:
			return "", nil, false
		}
	}
	raw := unquoteAttrValue([]byte(sb.String()))
	if action != nil {
		rest, leads := strings.CutPrefix(raw, actionMark)
		if !leads {
			return "", nil, false
		}
		raw = rest
	}
	return html.UnescapeString(raw), action, true
}

// hasToken reports whether the space-separated list s holds token, ASCII
// case-insensitively.
func hasToken(s, token string) bool {
	for _, t := range strings.FieldsFunc(s, isASCIIWhitespace) {
		if strings.EqualFold(t, token) {
			return true
		}
	}
	return false
}

func isASCIIWhitespace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\f', '\r':
		return true
	}
	return false
}
