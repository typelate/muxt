# 7 - Do Not Convert Markdown

## Context

I designed Markdown support for `muxt generate`: a `use_markdown_files` list in [`muxt.json`](../../reference/muxt-json.md) would name Markdown files, muxt would write an HTML fragment for each, and generated `TemplateData` methods would return the embedded HTML. A later mode would keep template actions in the Markdown live and report type errors at their place in the Markdown.

Designing it surfaced costs that have nothing to do with typed routes:

- a Markdown parser among the command's dependencies
- the first list of objects in a `muxt.json` entry
- three more methods on `TemplateData`: the HTML by Markdown path, the HTML by output path, and the Markdown text
- a record of which HTML files muxt wrote, so that it neither overwrites a hand-written file nor leaves a stale one
- a way around `//go:embed`, which cannot reach a Markdown file outside the package directory
- per-file CommonMark rules and extensions, already wanted before the first version existed

Converting Markdown to HTML needs nothing muxt knows. Only the last part does: reporting a type error in a generated template at its place in the source.

## Decision

Do not convert Markdown in muxt, and do not add a Markdown parser to its dependencies.

## Status

Decided

## Consequences

- A project that wants Markdown converts it in its own build step and embeds or parses the result itself.
- A `muxt.json` entry value stays a boolean, a string or a list of strings.
- A way for a generated template to name its source positions, so that `muxt check` reports an error where a person edits, would serve any preprocessor. It is not decided here.
