# muxt fmt

Re-indents `.gohtml` templates without changing what the browser renders.

```bash
muxt fmt -w .
```

```text
muxt fmt [flags] [path ...]
```

`muxt fmt` changes only the leading whitespace of existing lines, strips trailing whitespace, and collapses runs of blank lines to one. Outside template actions it never joins or splits a line and never edits a token. It leaves what it is unsure about as written, a whole element at a time. Inside an action, which never renders, it prints the action in one canonical form ([Actions](#actions)).

Like `gofmt`, it has no formatting options. Indentation is one tab per level. The flags only say where the result goes, and `-v` what was left as written.

| Flag | Description |
|---|---|
| `-w, --write` | Write the result to the source file instead of standard output. |
| `-l, --list` | Print the name of each file whose formatting differs. |
| `-d, --diff` | Print a unified diff instead of the formatted source. |
| `-v, --verbose` | Print on stderr each region left as written, and why ([What is left as written](#what-is-left-as-written)). |

The flags combine as they do in `gofmt`: `-l -w` lists and writes, and exits `1` when a file changed. With none of them, the formatted source goes to standard output ([reference_fmt_write.txt](../../../cmd/muxt/testdata/reference_fmt_write.txt), [reference_fmt_list.txt](../../../cmd/muxt/testdata/reference_fmt_list.txt), [reference_fmt_diff.txt](../../../cmd/muxt/testdata/reference_fmt_diff.txt)).

## Input

With no path, `muxt fmt` reads standard input and reports it as `<standard input>`. `-w` needs a file or directory and is rejected without one.

A path that is a file is formatted whatever its extension. A path that is a directory is walked for regular files ending in `.gohtml`. The walk skips:

- generated files, see [Generated files](#generated-files);
- directories named `testdata` or `vendor`, and directories starting with `.` or `_`;
- files starting with `.`;
- symbolic links. A link is formatted, and written through, only when it is named on the command line.

## Exit status

| Status | When |
|---|---|
| `0` | Every file was read, parsed and formatted. |
| `1` | A file could not be read or parsed, a file's Go package loaded with errors, a [`muxt:fmt`](../../how-to/keep-template-formatting.md) comment is not valid, a stylesheet that a static assets route serves is not there ([Stylesheets it could not read](#stylesheets-it-could-not-read)), standard input could not be read, the command line is wrong (`-w` with no path), or `-l` or `-d` found a file that would change. |

A warning never changes the exit status. A problem with one file is printed on stderr and the other files are still formatted. A template that does not parse is reported as `file:line:col: message` and left unchanged ([err_fmt_parse.txt](../../../cmd/muxt/testdata/err_fmt_parse.txt)). A path that does not exist is reported as the error opening it ([err_fmt_missing_file.txt](../../../cmd/muxt/testdata/err_fmt_missing_file.txt)).

## What it changes

Every line in the source is still in the output with the same text after its indentation, except inside actions ([Actions](#actions)). Only the whitespace before that text changes, and the whitespace after it is removed.

The safety rule, in terms of what a reader of the page could notice: whitespace between two pieces of content can change in amount, never in whether it exists and never in kind. A gap with no whitespace stays empty. A gap with spaces and no line break stays a gap with no line break. A gap with a line break keeps at least one line break. A space the browser shows between two words is still there, and two inline elements that touch still touch. `fmt` checks this against the HTML parser's own tree, so a gap is judged by the element the browser puts it in, not by where it sits in the source ([reference_fmt_write.txt](../../../cmd/muxt/testdata/reference_fmt_write.txt)).

Also:

- Spaces inside a line are left as written, and prose is never re-wrapped. There is no line width.
- Trailing whitespace is stripped only where the run is one `fmt` may re-indent; inside text it leaves as written it stays.
- Blank lines: a run of several becomes one. Blank lines are never added and never removed entirely. The final newline of the file is kept.
- Line endings are normalized to LF (CRLF and lone CR), everywhere in the file, like `gofmt`: raw text, attribute values, comments, and regions left as written or under `muxt:fmt off` included. The browser does the same before it reads the page, so the page does not change ([format_test.go](../../../internal/template/format/format_test.go), case "CRLF becomes LF"; [emit_test.go](../../../internal/template/format/emit_test.go)).
- Trim markers (`{{-`, `-}}`) are never added or removed. Whitespace that a trim marker removes at run time may be re-indented, since it is never rendered.
- Attribute continuation lines in a tag are indented one level deeper than the tag. Spaces after the tabs, used to line attributes up, are kept only when the source line already starts with tabs followed by spaces; otherwise the whole indent becomes tabs.

## Depth

Depth follows the tag structure of the source, one tab per level ([full_page.txtar](../../../internal/template/format/testdata/full_page.txtar)):

- A `>` or `/>` alone on a line sits at the depth of its tag.
- Element children go one level deeper than their element. `<html>`, `<head>`, `<body>` and `<!DOCTYPE>` stand at the same column, and their children go one level deeper.
- The bodies of `{{if}}`, `{{with}}`, `{{range}}` and their `{{else}}` branches go one level deeper than the keyword lines, which stay at the enclosing depth. A branch does not change the depth after its `{{end}}`.
- `{{template}}` and `{{block}}` are transparent: the content of a `{{block}}` sits at the depth of the block itself.
- `{{define}}` is a top-level declaration wherever it sits. Its opener, body and `{{end}}` start at column 0, and the body is indented from there.
- Optional end tags (`li`, `dt`, `dd`, `p`, `option`, `tr`, `td`, `th`, `thead`, `tbody`, `tfoot`, `colgroup`, `caption`) are implied the way the HTML Standard says. Any other element left unclosed ends at its parent's end tag.
- A multi-line `{{/* comment */}}` shifts as a unit, its continuation lines moving by the same amount as its first line, when each continuation line starts with the old indent. An action is laid out by its own rules ([Actions](#actions)).
- `<template>` contents are re-indented like any other markup.

## Actions

Actions are the one place `muxt fmt` edits tokens. Text inside `{{` and `}}` is never part of the page, so every action is printed from its parse tree in one canonical form: plain actions, the openers of `{{if}}`, `{{with}}`, `{{range}}`, `{{define}}` and `{{block}}`, `{{else}}` and `{{else if}}`, `{{end}}`, `{{template}}`, `{{break}}` and `{{continue}}`. That holds wherever the action sits, inside attribute values, `<pre>` and raw text elements included ([action_interiors.txtar](../../../internal/template/format/testdata/action_interiors.txtar), [actions_test.go](../../../internal/template/format/actions_test.go)).

What is normalized:

- Spacing. No space next to the delimiters, one space between words, ` | ` between pipeline stages, and `$i, $v := ` in declarations: `{{ range $i,$v:=.Items }}` becomes `{{range $i, $v := .Items}}`, and `{{end }}`, `{{ else }}` and `{{ break }}` become `{{end}}`, `{{else}}` and `{{break}}`.
- Parentheses are dropped unless they are needed. `gofmt` strips them only in `if`, `for` and `switch` headers and where they are doubled; `muxt fmt` also drops them around the head of any pipeline, in declarations and calls included. Parentheses around the whole first command of a pipeline, with nothing piped into it, go whatever they hold:

  | Before | After |
  |---|---|
  | `{{if (and (eq .A 1) (not .B))}}` | `{{if and (eq .A 1) (not .B)}}` |
  | `{{(index .M "k")}}` | `{{index .M "k"}}` |
  | `{{range (slice .L 1)}}` | `{{range slice .L 1}}` |
  | `{{$x := (len .X)}}` | `{{$x := len .X}}` |
  | `{{template "a" (printf "%s" .X)}}` | `{{template "a" printf "%s" .X}}` |
  | `{{((.X))}}` | `{{.X}}` |

  Everywhere else they stay, because there they change how the template runs: an argument (`printf "%s" (.X)`, `eq .A (1)`, `printf "%v" (nil)`, the inner parentheses of `and (eq .A 1) (not .B)`), a later stage (`.X | (len)`, `.X | (printf "%s" .A)`), a pipeline followed by a field (`(index .M "k").Name`), one that declares a variable (`($y := .X)`), and, in a plain action without declarations, one that calls `html` or `urlquery` (`{{(html .X) | printf "%s"}}`). `html/template` checks only that pipeline for those escapers, allows them only as its last command, and does not look inside parentheses, so `{{if (html .X)}}` still becomes `{{if html .X}}`. The differences: a bare constant argument takes the parameter's type while `(1)` is an `int`; `(nil)` as an argument is an error while bare `nil` is a nil value; `(.X)` unwraps an `any` that holds nil; a parenthesized later stage refuses the piped value, so `.X | (printf "%s" .A)` is an error where `.X | printf "%s" .A` is not. Parentheses are never added.
- Line breaks. A pipeline the source breaks between stages is printed one stage per line with the `|` leading each continuation line, and a command the source breaks between arguments is printed one argument per line, wherever the action is. An action that starts its line (only whitespace before it) is also split when it is complex: a pipeline with four or more stages, or a command with three or more parenthesized arguments. An action inside a start tag or in the middle of text stays on one line unless you broke it. Each continuation line is one tab deeper than the line the action starts on. When a command's arguments split in a pipeline of two or more stages, the stages split too, and the arguments go one level deeper than the stage lines, so a `|` line never reads as an argument. A parenthesized pipeline that itself splits recurses one level deeper and closes with `)` on its own line at the argument's indentation. Whenever an action spans lines, its closing delimiter goes on a line of its own at the indentation of the line the action starts on. Any other line break inside an action is dropped, so a short action that spans lines becomes one line.

```gohtml
{{if and
		(eq .Kind "a")
		(ne .Name "")
	| not
}}
	<p>{{.Name}}</p>
{{end}}
{{if and
	(eq .Kind "a")
	(ne .Name "")
	(not .Hidden)
}}
	<h1>{{.Name | printf "%s!"}}</h1>
	{{.Items
		| len
		| printf "%d items"
		| html
	}}
{{end}}
```

What is kept:

- String, raw string, number and character literals as written (`0x1F` stays `0x1F`, a backquoted string keeps its backquotes), and the names of `{{define}}`, `{{block}}` and `{{template}}` as written, except route names; see [Define patterns](#define-patterns).
- The delimiters, custom ones included, and the trim markers: `{{-  .X  -}}` becomes `{{- .X -}}`.
- Comments, `{{/* ... */}}`, which shift with their line but are otherwise untouched.
- Actions inside a `muxt:fmt off` or `preserve` region.

After printing, `fmt` parses its output again and checks that every action has the same parse tree as before, nested in the same branches, defines and blocks and in the same body or `{{else}}` list, positions and spacing aside and route names rewritten everywhere they appear. It reports an error rather than write a file where it does not, and also when it cannot find an action in the source to print it, so no action is left unformatted silently.

## Define patterns

A `{{define}}`, `{{block}}` or `{{template}}` name that muxt reads as a route (an HTTP pattern, optionally followed by a status code and a handler call) is written in one canonical form: method, pattern, status code and call separated by single spaces, and the call printed as `gofmt` prints Go, with no spaces inside the parentheses and `, ` between arguments. The literal keeps its quotes, double or backquoted, and string arguments are kept as written ([names_test.go](../../../internal/template/format/names_test.go)).

```gohtml
{{define "GET  /x/{id}   M( ctx , id )"}}
```

becomes

```gohtml
{{define "GET /x/{id} M(ctx, id)"}}
```

Any other name is left as written: a partial such as `"with  spaces"`, and a route name whose call does not parse as Go, holds a comment or spans lines.

A template is looked up by its exact name, so every reference to it changes together or none does. In one file, `fmt` rewrites the define and its `{{template}}` calls alike, and leaves them all as written when one sits in a `muxt:fmt` region. A call is renamed only together with the define it resolves to: a call whose exact name no define or block of the file or package declares (a template added from Go, or a typo) is left as written, since its canonical spelling may name a different template. Across the package, it rewrites a name only when every template of the package that names it is formatted in the same run or already spells it canonically. Format only the define while another template of the package calls it the old way, and both are left as written; run `muxt fmt -w .` on the package to rewrite them together ([fmt_test.go](../../../internal/cli/fmt_test.go)).

The generated routes file names each route template too, and Go code that calls `ExecuteTemplate` may. Run `muxt generate` after formatting. Until then, `muxt check` reports the route as having no generated handler and the old name as not found.

## What is left as written

When `muxt fmt` cannot be sure a change is invisible, it leaves the whole element as written: opening line, body and closing line. The parent's closing tag still lands at the parent's depth, and the siblings are still re-indented.

With `-v`, `fmt` prints on stderr one line per region, in source order, after the file's stylesheet line or note:

```text
file:line:col: left as written: reason
```

The place is the `<` of the element's start tag, the `{{define}}`, the `muxt:fmt` comment, the action of a raw string, or `1:1` for a file kept whole for any other reason. `<standard input>` names standard input. A region is only reported where its content spans lines, and a region inside another is not reported. The line is not a warning: it never changes the exit status, and without `-v` nothing of it is printed. A file that does not parse prints its error only. When an unsure element keeps its siblings or the branch around it as written too, the line names that element, and its reason ends with `; its siblings are left as written too` or `; the branch around it is left as written too`; the siblings and the branch get no line of their own. A file with a stylesheet `fmt` could not read is one region at `1:1`, with the reason of the stylesheet ([reference_fmt_verbose.txt](../../../cmd/muxt/testdata/reference_fmt_verbose.txt), [fmt_verbose_test.go](../../../internal/cli/fmt_verbose_test.go)).

The cases, each with the reason `-v` prints:

- Text of `script`, `style`, `textarea`, `title`, `pre`, `iframe`, `noembed`, `noframes`, `noscript`, `listing`, `xmp`, `plaintext` and other raw text elements. Every byte after `>` up to the closing tag counts, including a line break the parser drops. `raw text element`.
- Any element whose computed `white-space` preserves whitespace (`pre`, `pre-wrap`, `break-spaces`), and everything inside it. Under `pre-line` the whitespace is re-indented but the number of line breaks is kept exactly. `white-space is preserved by CSS`.
- Elements whose CSS it cannot see. `CSS is unknown: a rule that may match sets white-space`, `CSS is unknown: an action may set the style attribute` or `CSS is unknown: a stylesheet could not be read or parsed`. A rule that sets `white-space`, `white-space-collapse` or `all` and might match the element makes it unknown, as does a stylesheet that could not be loaded or a `style` attribute that contains an action. So does such a rule inside `@media`, `@supports`, `@container` or `@layer` that could give the element a different `white-space`, or an `all: revert`. `all: unset` and `all: initial` keep the element collapsing, so it is still re-indented ([whitespace_test.go](../../../internal/analysis/html/whitespace_test.go)). A class that no such rule names is harmless when a package is loaded: display (block or inline) does not matter, only `white-space` does.
- Every element with a `class` or `id`, when no Go package embeds the file (standard input, a file outside a module, a file in a directory with no Go package, or one beside a package that embeds other files). Author CSS is unknown there, even next to a `<style>` element, since that may not be all the CSS. Apart from standard input, `fmt` prints a note ([Files no package embeds](#files-no-package-embeds), [reference_fmt_stdin_style.txt](../../../cmd/muxt/testdata/reference_fmt_stdin_style.txt)). `CSS is unknown: class or id, and no Go package embeds the file`.
- Custom elements (a tag name with a hyphen, or an `is=` attribute) and declarative shadow hosts (an element with a `<template shadowrootmode>` child), because script or the shadow tree may restyle them. `custom element`, `shadow host`.
- Text inside SVG (`text`, `tspan`, `textPath`, and any SVG element with text or an action of its own) and MathML token elements (`mi`, `mo`, `mn`, `ms`, `mtext`, `annotation-xml`), because those do not follow the HTML collapsing rules. `SVG text`, `MathML token element`.
- Misnested markup that the browser moves or repairs (a stray `</p>`, table content foster-parented out of its table, an unclosed `pre` held open past an end tag). The gap goes to the most preserving of the elements it could belong to ([misnested.txtar](../../../internal/template/format/testdata/misnested.txtar), [unclosed_p.txtar](../../../internal/template/format/testdata/unclosed_p.txtar)). A dropped tag (an `<html>`, `<head>` or `<body>` in a define whose caller writes text first) or a foster-parented element is left as written when a white-space rule with a combinator may match it or its descendants differently in the browser's tree. For a dropped tag, a rule whose values all collapse (`normal`, `nowrap`) does not count where the elements it may match collapse without it: matched or not, they collapse ([unsure_match.txtar](../../../internal/template/format/testdata/unsure_match.txtar)). A rule with a preserving value always counts, even on an element that preserves without it, and a foster-parented element is left as written under either kind of rule. `misnested markup`, followed by `at line:col` when the markup that caused it is not at the region's place.
- Tags it cannot read: a start tag cut off by an action in a way the parser cannot follow, markup the template parser reads as text that changes how a browser reads the rest of the file ([unread_raw_text_tag.txtar](../../../internal/template/format/testdata/unread_raw_text_tag.txtar)), and a head with text but no `<body>` element anywhere in the file. The last two leave the whole file as written. `tag could not be read`, followed by `at line:col` of the tag when it is not at the region's place; `markup the parser cannot follow`; `head text with no body element`.
- Regions you mark with a [`muxt:fmt` directive](../../how-to/keep-template-formatting.md). `muxt:fmt` and the verb as written, such as `muxt:fmt off`.
- A `{{define}}` body, left as written with the define. `self-closing tag is ambiguous` for a self-closing tag in it, `called from an attribute or raw text` and `called where white-space is kept or unknown` for its call sites ([Define bodies and call sites](#define-bodies-and-call-sites)).
- A whole file with no HTML element (`no HTML element`), and one with a self-closed element that is not void, outside any define or in a define the file calls (`self-closing tag is ambiguous`).

A list of siblings is treated as a unit in one respect. When any gap in it is left as written because `muxt fmt` is unsure about white-space (unknown CSS, an unresolved caller), every gap in that list is left as written, including trimmed ones, and so is everything inside it. A `pre`, `script`, custom element or SVG does not do this: such an element is an island, and its siblings are still re-indented. A branch of `{{if}}`, `{{with}}` or `{{range}}` whose body is left as written keeps its own keyword lines (the opener, `{{else}}` and `{{end}}`) as written too. That freeze reaches outward through any enclosing branch bodies, keyword lines included, and stops at the nearest element, `{{block}}` body or define body, where the frozen branch is an island and its siblings are still re-indented. An unsure element whose content spans several lines freezes its list wherever it starts on a line; a line break inside its start tag does not.

When `muxt fmt` cannot tell whether whitespace matters, it does not format that part. Unresolvable stylesheets are an example ([reference_static_files_fmt_unresolved.txt](../../../cmd/muxt/testdata/reference_static_files_fmt_unresolved.txt)).

## Where CSS comes from

CSS decides whether an element is block or inline and whether it preserves whitespace. `muxt fmt` reads author CSS from the package that embeds the file, in three places:

1. `<style>` elements in the templates of the file's own package.
2. `style` attributes.
3. Stylesheets that a `<link rel="stylesheet">` or an `@import` reaches through the static assets route of `muxt generate`.

The route is recorded in the header of the generated file. A `href` under the `--output-static-assets-path`, written out or as `{{.Path.ReadStatic}}app.css`, is read from the `--input-static-assets-directory`, and so is each sheet it imports from there ([Static assets](generate.md#static-assets), [reference_static_files_fmt.txt](../../../cmd/muxt/testdata/reference_static_files_fmt.txt)).

A stylesheet anywhere else cannot be read: another site, a path no static assets route serves, or a file that is not there. Then author CSS is unknown for the whole template set, and every element is left as written, with or without a class or id.

The templates of a package are all read, even when only one is named, because a layout may link the sheet that styles a partial. They are the files the package embeds with `//go:embed` whose names end in `.gohtml`, `.html`, `.htm`, `.tmpl` or `.gotmpl` ([reference_static_files_fmt_html_context.txt](../../../cmd/muxt/testdata/reference_static_files_fmt_html_context.txt)), and the other files of the run in the same directory. Other embedded files are not read. When one of the templates cannot be read or parsed, author CSS is unknown, the named file is left as written, and the unreadable one is reported with exit status `1` ([reference_static_files_fmt_unreadable_context.txt](../../../cmd/muxt/testdata/reference_static_files_fmt_unreadable_context.txt), [reference_static_files_fmt_broken_context.txt](../../../cmd/muxt/testdata/reference_static_files_fmt_broken_context.txt)).

When the package itself loads with errors, such as a `//go:embed` pattern that matches no file, the templates it embeds may be incomplete. Author CSS is unknown, and the load error is reported once, with exit status `1` ([err_fmt_package_load.txt](../../../cmd/muxt/testdata/err_fmt_package_load.txt)).

CSS is per package. A template in another directory belongs to another package, and its `<style>` elements and links do not apply, even when both directories are formatted in one run ([reference_fmt_package_per_directory.txt](../../../cmd/muxt/testdata/reference_fmt_package_per_directory.txt)).

### Stylesheets it could not read

For each stylesheet it could not read, `fmt` prints one line on stderr per run, at the first `<link>` or `@import` that names it, as `file:line:col`. An `@import` in a sheet is placed in that sheet's file. The sheet is named as written in the template (`/styles.css`, `https://cdn.example/site.css`, `{{.CSS}}`), or by its resolved path when a static assets route serves it.

| Sheet | Line | Exit status |
|---|---|---|
| Served by a static assets route, file not there | `file:line:col: stylesheet "X" could not be read; elements are left as written` | `1` |
| Anywhere else | `warning: file:line:col: stylesheet "X" could not be read; elements are left as written` | unchanged |

A file is still formatted, listed, diffed or written as it would be without the line, and the status applies after every file has been handled ([err_fmt_served_stylesheet_missing.txt](../../../cmd/muxt/testdata/err_fmt_served_stylesheet_missing.txt), [reference_static_files_fmt_unresolved.txt](../../../cmd/muxt/testdata/reference_static_files_fmt_unresolved.txt)).

"Anywhere else" includes another site, a path no static assets route serves, a directory, a file `//go:embed` leaves out, and a `<link>` whose `rel` or `href` is an action other than the assets path call; the line names its `href`. A file outside any package that links such a sheet gets this warning and the note below. Standard input prints no stylesheet line. A package that failed to load, or a template that could not be read or parsed, prints its own error instead ([stylesheet_links_test.go](../../../internal/analysis/html/stylesheet_links_test.go), [fmt_why_test.go](../../../internal/cli/fmt_why_test.go)).

### Files no package embeds

For the first file of a run that no Go package embeds and that holds an element with a `class` or `id`, `fmt` prints once:

```text
warning: file: no Go package embeds this file; elements with a class or id are left as written
```

A file outside a module, one in a directory with no Go package, and one beside a package that embeds other files are all such files. A file with no such element is formatted in full and gets no note ([reference_fmt_outside_package.txt](../../../cmd/muxt/testdata/reference_fmt_outside_package.txt), [reference_fmt_unembedded_file.txt](../../../cmd/muxt/testdata/reference_fmt_unembedded_file.txt)).

## Which package a file belongs to

A file belongs to the nearest Go package, starting in its directory and going up, that embeds it. Templates in `templates/` that are embedded by `//go:embed templates/*.gohtml` in the parent directory belong to the parent's package, so that package's `<style>` elements, defines and static assets apply to them ([reference_fmt_package_subdirectory.txt](../../../cmd/muxt/testdata/reference_fmt_package_subdirectory.txt), [reference_fmt_package_subdirectory_static_assets.txt](../../../cmd/muxt/testdata/reference_fmt_package_subdirectory_static_assets.txt)). When more than one package embeds a file, the nearest one wins ([reference_fmt_package_subdirectory_parent_wins.txt](../../../cmd/muxt/testdata/reference_fmt_package_subdirectory_parent_wins.txt)). Standard input has no package.

## Define bodies and call sites

([define_call_sites.txtar](../../../internal/template/format/testdata/define_call_sites.txtar), [document_template_calls.txtar](../../../internal/template/format/testdata/document_template_calls.txtar))

A `{{define}}` body is formatted according to where it is called. For each `{{template}}` or `{{block}}` call in the package, `fmt` looks at the element that holds the call and takes the most preserving answer across all call sites. A body called only from collapsing contexts is re-indented. A body called from inside `<pre>`, a `white-space: pre` element, an attribute value, `<textarea>`, or a raw text element is left as written, and a body called from `pre-line` keeps its line break count.

The limits:

- A define that is a route (its name is an HTTP pattern), a define nothing calls, and a define called only from another Go package are assumed to be called from collapsing contexts. If one is called from `<pre>` somewhere `fmt` cannot see, re-indenting it can change what the browser shows; mark it with a `muxt:fmt` directive.
- A `{{template}}` call whose define `fmt` cannot find (it lives in a file not in the run) in `<head>` or in a table section is assumed to emit what belongs there only when every element that could own the text that follows collapses whitespace. Otherwise the call is treated as possibly writing text, and the surrounding gaps are left as written.

## Generated files

When walking a directory, `muxt fmt` skips a file whose first non-blank line is a single template comment or HTML comment matching Go's convention, `Code generated ... DO NOT EDIT.`, as in `{{/* Code generated by a tool. DO NOT EDIT. */}}`. The comment must be on its own line and must be one comment. A generated file named on the command line is formatted ([reference_fmt_generated_skip.txt](../../../cmd/muxt/testdata/reference_fmt_generated_skip.txt)).

## Migrating a project

A project that serves its stylesheets by hand (an `http.FileServerFS` registered on the mux beside `TemplateRoutes`) hides them from `fmt`: no `<link rel="stylesheet">` resolves, so author CSS is unknown and all of the file's markup is left as written. `fmt` warns of each such sheet. Let `muxt generate` serve the directory instead:

```bash
muxt generate --input-static-assets-directory=assets --output-static-assets-path=/static
```

Remove the hand-written file server for that directory and link the sheets under the new path, as `{{.Path.ReadStatic}}app.css` or `/static/app.css`. The generated file's header records both flags, and `fmt` reads them back ([Static assets](generate.md#static-assets)). Run `muxt fmt -l .` before and after: files left alone because their CSS was unknown get formatted.

## Limits

- CSS is read per package. When the page shell that holds the `<link>` lives in another Go package, the templates of this package see no author CSS beyond their own `<style>` elements.
- **Standard input has no package.** It belongs to no Go package, even when `muxt fmt` runs in a package directory: an editor pipes a buffer from wherever it runs, so the package there may not be the buffer's ([reference_fmt_stdin_package.txt](../../../cmd/muxt/testdata/reference_fmt_stdin_package.txt)).
- **Raw strings that span lines.** An action holding a raw string literal that spans lines is left as written whole, opening line included. `raw string spans lines`.
- **Names that differ only in spacing.** Two defines whose names differ only in spacing are left as written.
- **Route names with no package to look through.** Standard input and a file outside a Go package have no package to look through, and a package that loads with errors or holds a template that cannot be read or parsed cannot be looked through whole, so their route names are left as written.
- **Static assets are never templates.** Files under the `--input-static-assets-directory` are read only as stylesheets, never as templates, even when the package embeds them ([reference_static_files_fmt_assets_not_templates.txt](../../../cmd/muxt/testdata/reference_static_files_fmt_assets_not_templates.txt)).
- **Content on one line.** An element left as written whose content is on one line still has its lines re-indented, the continuation lines of its start tag included: white-space between attributes is never rendered ([format_test.go](../../../internal/template/format/format_test.go)).
