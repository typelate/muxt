package analysis

import (
	"strings"

	"github.com/typelate/htt"

	"github.com/typelate/muxt/internal/source"
)

// actionSpans are the stretches of a {{template}} action, in the file that
// holds the text of the template it is written in: the whole action, from its
// left delimiter to the byte after its right one, and the name of the template
// it calls inside the quotes. A stretch is not valid when the file cannot be
// located, such as for a template whose source is unknown, and the name is not
// valid when the action does not write it as a string literal.
func actionSpans(variable source.Variable, tree *htt.Tree, node *htt.TemplateNode) (action, name source.Span) {
	text := variable.Definitions[tree.Name].Text
	start, end := int(node.Start()), int(node.End())
	written := node.String()
	quoted, ok := quotedName(written)
	// A {{block}} stands for the call of its template, but the node reaches
	// to the {{end}} that closes its body: the action is its opening clause.
	if ok && isBlock(written) {
		if i := strings.Index(written[quoted.end:], "}}"); i >= 0 {
			end = start + quoted.end + i + len("}}")
		}
	}
	action = text.Span(start, end)
	if !ok {
		return action, source.Span{}
	}
	return action, text.Span(start+quoted.start, start+quoted.end)
}

// isBlock reports whether the text of an action is a {{block}} clause.
func isBlock(action string) bool {
	keyword := strings.TrimLeft(strings.TrimPrefix(action, "{{"), "- \t\r\n")
	return strings.HasPrefix(keyword, "block") && strings.IndexAny(keyword[len("block"):], " \t\r\n\"`") == 0
}

// quoted is where a string literal's content begins and ends in the text of an
// action.
type quoted struct{ start, end int }

// quotedName finds the first string literal of an action's text, the name of
// the template, and reports the bytes between its quotes.
func quotedName(action string) (quoted, bool) {
	open := strings.IndexAny(action, "\"`")
	if open < 0 {
		return quoted{}, false
	}
	quote := action[open]
	for i := open + 1; i < len(action); i++ {
		switch {
		case quote == '"' && action[i] == '\\':
			i++
		case action[i] == quote:
			return quoted{start: open + 1, end: i}, true
		}
	}
	return quoted{}, false
}

// callSpan is the stretch of an ExecuteTemplate call, from its first byte to
// the byte after its closing parenthesis.
func callSpan(c source.Call) source.Span {
	return source.Span{Position: c.Position, Length: c.End.Offset - c.Position.Offset, End: c.End}
}
