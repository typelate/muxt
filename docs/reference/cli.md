# CLI Reference

`muxt` loads the working directory's package like the `go` command, honoring `GOWORK`, `GOFLAGS`, and `GOROOT`. Failures print to stderr and exit `1`.

## Commands

| Command | Aliases | Does |
|---|---|---|
| [`generate`](commands/generate.md) | `gen`, `g` | Write the routes file. Sub-commands `config`, `package`, `def` ([generate](commands/generate.md#muxtjson)). |
| [`check`](commands/check.md) | `c` | Type-check each template against the data it receives. |
| [`fmt`](commands/fmt.md) | | Format `.gohtml` files without changing the rendered page. |
| [`list-template-callers`](commands/list-template-callers.md) | `callers` | List what renders each template. |
| [`list-template-calls`](commands/list-template-calls.md) | `calls` | List the `{{template}}` calls each template makes. |
| [`explore-module`](commands/explore-module.md) | `explore` | List every muxt package in the module. |
| [`generate-fake-server`](commands/generate-fake-server.md) | | Write a fake server for browsing routes. |
| [`test-template-mutations`](commands/test-template-mutations.md) | `mut`, `m` | Report template actions no test catches. |
| [`test`](commands/test.md) | | Run go test on muxt's engine; write template coverage. |
| [`version`](commands/version.md) | `v` | Print the version. |
| [`documentation`](commands/documentation.md) | `docs`, `d` | Print an embedded documentation page or example file by path, list a directory, or search with `--query`. |
| `completion` | | Print a shell completion script for `bash`, `fish`, `powershell`, or `zsh`. |

`check`, `list-template-calls`, `list-template-callers` and `test-template-mutations` take one optional `[package-dir]`, resolved like `-C`. Import paths and `...` patterns are rejected.

Each command's `--help` shows its summary and the line naming its full reference page. `muxt --help` gives an overview instead: what muxt does, the usual order of its main commands, and where its documentation is.

What each command reads from a `muxt.json` is in the table in [muxt.json](muxt-json.md).

`muxt` with no subcommand prints the resolved configuration, the package's routes, and the functions registered with `Funcs`; `--use-receiver-type` adds the receiver's methods. A setting given on the command line, by any spelling, shows under `flags:`. With no `muxt.json`, every other setting shows under `defaults:`; with one, a group a `muxt.json` supplies is headed by the file's absolute path:

```text
Configuration:
  defaults:
    "input_static_assets_directory": ""
    "output_datastar": false
    ...
    "use_templates_variable": ["templates"]

Template Routes:
  - GET /{$} List(ctx)

Template Functions:
```

A name defined in another package's files and again later in the chain is listed under `Overrides:`, with the `file:line:col` of each `{{define` ([rule](templates-variable.md#sharing-another-packages-files)):

```text
Overrides:
  - layout
      replaced: /home/me/app/fragments/layout.gohtml:1:1
      kept:     /home/me/app/workspace/over.gohtml:1:1
```

`--format json` has an `overrides` array of `{name, replaced, kept}`; `replaced` and `kept` are [positions](json-output.md#positions-and-identifiers).

### JSON output

`--format json` prints one object: `schema`, `muxt_version`, and for `muxt`, `list-template-calls` and `list-template-callers` a `sets` array with one element for each templates variable of each package run. Every key, and every position and identifier in it, is in [JSON output](json-output.md); the structs that decode it are in the package `github.com/typelate/muxt/command/schema0`.

### Keyed output

A run with no flags in the directory of a [`muxt.json`](muxt-json.md) is keyed, however many entries the file has: `check`, `list-template-calls`, `list-template-callers`, bare `muxt` and `generate -v` print each package's key on a line of its own ahead of its output, and `--format json` is one object whose `sets` has an element for each templates variable of each entry, each with its `key` and `entry`. A run in a package directory, or one configured by flags, prints no key, and no element of its `sets` has a `key`.

## Flags

`--use-*` flags name code muxt reads. `--output-*` flags shape code `generate` writes. Single-command flags (`--match`, `-o`, the mutation flags) are on that command's page.

| Flag | Default | Description |
|---|---|---|
| `-C, --change-directory` | | Change directory before running. Accepted anywhere on the line. |
| `--use-templates-variable` | `templates` | Package-level `*template.Template` variable. Repeatable ([templates-variable.md](templates-variable.md#multiple-template-variables)). Not accepted by `explore-module`, `generate-fake-server`, or `version`. |
| `--use-receiver-type` | | Type whose method signatures give each call its parameter and result types ([type resolution](call-parameters.md#type-resolution)). Accepted by the root command and `generate`; `check` reads it from the generated file. |
| `--use-receiver-type-package` | current package | Import path that holds `--use-receiver-type`. Accepted by the root command and `generate`. |
| `--format` | `text` | `text` or `json` ([JSON output](json-output.md)). Accepted by the root command, `explore-module`, the list commands, and `test-template-mutations`. |
| `-v, --verbose` | `false` | More output; each command page says what. Accepted by every command but `test`, `documentation`, `completion`, `help`, `generate config` and `generate def`; `fmt` prints the regions it leaves as written ([fmt](commands/fmt.md#what-is-left-as-written)); `list-template-calls`, `list-template-callers`, `explore-module` and `generate-fake-server` accept it and print no more. `muxt --version` prints what `muxt version` prints. |

```bash
muxt -C ./web generate --use-receiver-type=Server
```

### `generate` output flags

| Flag | Default | Description |
|---|---|---|
| `--output-file` | `template_routes.go` | Name of the generated routes file in the working directory. |
| `--output-routes-func` | `TemplateRoutes` | Function that registers handlers on an `*http.ServeMux`. |
| `--output-receiver-interface` | `RoutesReceiver` | Interface listing the methods the routes call. |
| `--output-template-data-type` | `TemplateData` | Type passed to route templates. |
| `--output-sse-template-data-type` | `SSETemplateData` | Type passed to Server-Sent Events route templates. |
| `--output-template-route-paths-type` | `TemplateRoutePaths` | Type whose methods build route paths. Ignored for a package under `packages` when `muxt.json` has `route_paths` ([`route_paths`](muxt-json.md#route_paths)). |
| `--output-template-route-type` | `TemplateRoute`, or the paths type name with `Route` appended when `--output-template-route-paths-type` names another type | Type the methods of `--output-template-route-builder-type` return. Each file generated into one package needs its own ([reference_multiple_generated_routes_named_after_paths_type.txt](../../cmd/muxt/testdata/reference_multiple_generated_routes_named_after_paths_type.txt)). Ignored for a package under `packages` when `muxt.json` has `route_paths` ([`route_paths`](muxt-json.md#route_paths)). |
| `--output-template-route-builder-type` | the route type name with `Builder` appended | Type `TemplateData.Route` returns. Its methods mirror those of the paths type and return the route type. Ignored for a package under `packages` when `muxt.json` has `route_paths` ([`route_paths`](muxt-json.md#route_paths)). |
| `--output-routes-func-with-logger-param` | `false` | Add a `*slog.Logger` parameter. |
| `--output-routes-func-with-path-prefix-param` | `false` | Add a `pathsPrefix string` parameter. |
| `--output-routes-func-with-middleware-param` | `false` | Add a `middleware func(http.Handler) http.Handler` parameter. |
| `--output-multiple-files` | `false` | Write one generated file per template source file. |
| `--output-multipart-max-memory` | `32 MiB` | Memory limit passed to `ParseMultipartForm` for `multipart` arguments. Accepts `32MB`, `64MiB`, `1GB`. |
| `--input-static-assets-directory` | | Directory inside the templates package, relative to it, to embed and serve under `--output-static-assets-path`. Requires `--output-static-assets-path` ([static assets](commands/generate.md#static-assets)). |
| `--output-static-assets-path` | | URL path the files of `--input-static-assets-directory` are served under with `GET`; a trailing `/` is added. Adds a `TemplateRoutePaths` method returning it. Requires `--input-static-assets-directory` ([static assets](commands/generate.md#static-assets)). |
| `--output-htmx` | `false` | Add HTMX request and response header helpers to the template data type ([reference_output_htmx.txt](../../cmd/muxt/testdata/reference_output_htmx.txt)). |
| `--output-datastar` | `false` | Frame Server-Sent Events as Datastar `datastar-patch-elements` events and enable `signals` ([Server-Sent Events](call-parameters.md#server-sent-events)). Excludes `--output-htmx`. |
| `--output-exported-default-identifiers` | `true` | `false` makes the default names above unexported. Explicit `--output-*` names are used as given. |
| `--output-muxt-version` | `true` | `false` omits the `// muxt version:` header and the `MuxtVersion` method. |

### Deprecated flags

Each still works on `generate` and `generate package` and prints `Flag --old has been deprecated, use --new instead`. Of these, the other commands accept only `--templates-variable`. `check` also accepts `--receiver-type` and ignores it: it reads the receiver from the generated routes file.

| Old | New |
|---|---|
| `--templates-variable`, `--find-templates-variable` | `--use-templates-variable` |
| `--receiver-type`, `--find-receiver-type` | `--use-receiver-type` |
| `--receiver-type-package`, `--find-receiver-type-package` | `--use-receiver-type-package` |
| `--receiver-interface` | `--output-receiver-interface` |
| `--routes-func` | `--output-routes-func` |
| `--template-data-type` | `--output-template-data-type` |
| `--template-route-paths-type` | `--output-template-route-paths-type` |
| `--logger` | `--output-routes-func-with-logger-param` |
| `--path-prefix` | `--output-routes-func-with-path-prefix-param` |
| `--output-htmx-helpers` | `--output-htmx` |

## Troubleshooting

These are the messages that most often stop `generate` and `check`, with the usual cause.

| Message | Cause and fix |
|---|---|
| `unknown command` and similar | A binary installed with `go install github.com/typelate/muxt@latest` can fall behind the version the project was written for. Run the project's pinned version with `go tool muxt`, which needs `go get -tool github.com/typelate/muxt` once ([Quick Start](../tutorials/quick-start.md)). |
| `no Go package found at DIR` | `DIR` holds no Go files, as at a repository root whose packages are in subdirectories. Run the command from the package directory that declares the templates variable, or pass `-C <dir>` (`go tool muxt -C ./web check`). The following lines say what the loader found (`go/packages loaded no packages` in an empty directory), and `GOWORK`, `GOFLAGS` and `GOROOT` are inherited ([internal/load/diagnostic.go](../../internal/load/diagnostic.go)). |
| `variable templates not found in package PATH` | The package has no package-level `var` with that name and an initializer. Check that the directory is the right one, and that `--use-templates-variable` names the variable if it is not `templates`. A variable declared without a value and assigned in `init` or another function is not found, because only the initializer expression is read ([templates-variable.md](templates-variable.md)). |
| `Funcs: cannot read funcs: muxt reads a template.FuncMap literal, or a package-level var or const holding one (got build())` | `Funcs` was given a function result, a parameter, or a variable muxt cannot trace to a literal, such as a map filled in `init`. Pass a `template.FuncMap{...}` literal, or the name of a package-level var or const initialized with one ([supported initializers](templates-variable.md#supported-initializers)). |
| `unsupported function ParseGlob: use ParseFS with an embed.FS` | The initializer calls a package-level template function muxt does not evaluate, here `template.ParseGlob`. Use `template.ParseFS` with an `embed.FS` ([supported initializers](templates-variable.md#supported-initializers)). A chained call it does not evaluate reports `unsupported method NAME`. |
| `expected string literal got pattern` | A file pattern or template name argument is neither a string literal nor a package-level const or var initialized with one. A value computed at run time, such as a function result, fails this way ([supported initializers](templates-variable.md#supported-initializers)). |
| `unknown command "test-template-mutations"` | The `muxt` found first on `PATH` predates that command. This is the usual sign of a stale `~/bin/muxt` or `$(go env GOPATH)/bin/muxt` beside a project that expects a newer one. Run the version the project pins with `go tool muxt`, installed by `go get -tool github.com/typelate/muxt`, or update the binary. `muxt version` prints which one ran. |
| `unknown argument sse` | A template name call passes `sse` as an argument. The render callback is named `execute`; the message ends with `did you mean NAME?` when a name in scope is close, and otherwise lists every name in scope. `sse` is only the wrapper `sse(Method(...))`, and a callback with an `sse` prefix such as `sseClock` is in scope only inside that wrapper ([call parameters](call-parameters.md#server-sent-events)). The `execute` callback first appears in v0.20.0-dev.6 (commit 7162558b), so a template written for an earlier release fails this way under a newer binary. |

The messages about `FuncMap`, `ParseGlob` and string literals come from muxt's template checker (`internal/check`, derived from typelate/check and htt).
