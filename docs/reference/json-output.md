# JSON output

`--format json` makes `muxt`, `list-template-calls`, `list-template-callers`, `explore-module` and `test-template-mutations` print one JSON object. Each is decoded by a struct of the package `github.com/typelate/muxt/command/schema0`; the sections below say which. `check` has no JSON form, and `muxt version` prints text.

A run that fails prints nothing to stdout, the message to stderr, and exits `1`, with either format.

## Schema number

Every object has `schema`, the number of the key set, and `muxt_version`, the version of the muxt that printed it. `schema` is `0`. Schema 0 may change in any muxt release until muxt reaches version 1; a release that changes it says so in its notes. `muxt_version` names the release that printed the output.

## Positions and identifiers

A position is `file`, `line`, `column` and `offset`: the absolute path, the 1-based line, the 1-based column in bytes, and the 0-based byte offset in the file. A stretch also has `end_line`, `end_column` and `end_offset`, which name the byte after the last.

An identifier is `name`, `package` and the `position` of its declaration. A type is its `text` and an identifier for each named type in it. An identifier has the position of its declaration, in the Go files of its package, whether that is the described package, another package of the module, a dependency or the standard library. A builtin, a type parameter, a builtin template function, and an identifier whose declaration muxt cannot find in its package's source files have none; for `explore-module` that includes a receiver in a package outside the module and a paths type a hub declares.

A key marked optional is left out when its value is absent, empty, false or zero. Keys are snake_case. Values such as template names, `muxt.json` setting keys and `KILL` are data and keep their spelling.

<!-- schema0:begin -->

## Shapes

The shapes every output uses.

### Position

Position is a place in a file, or a stretch of it when the end is set.

| Key | JSON type | Description |
|---|---|---|
| `file` | string | File is the absolute path of the file. |
| `line` | number | Line is 1-based. |
| `column` | number | Column is 1-based and counts bytes, not runes. |
| `offset` | number | Offset is the 0-based byte offset in the file. |
| `end_line` | number, optional | EndLine is the line of the end of a stretch; it is set with EndColumn and EndOffset. |
| `end_column` | number, optional | EndColumn is the column of the byte after the stretch. |
| `end_offset` | number, optional | EndOffset is the byte offset of the byte after the stretch. |

### Identifier

Identifier is a Go identifier and where it is declared.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the identifier as written in Go. |
| `package` | string, optional | Package is the import path of the declaring package; it is absent for a builtin such as string or error. |
| `position` | [Position](#position), optional | Position is the declaration of the name; it is absent for a builtin and for a declaration muxt cannot find in the package's source files. |

### Type

Type is a Go type as text, with each mention of a named type in it.

| Key | JSON type | Description |
|---|---|---|
| `text` | string | Text is the type as Go writes it, such as "*TemplateData[*Server, []Row]". |
| `names` | array of [TypeName](#typename), optional | Names has one element per mention, in the order of Text. A mention runs from Start to End in Text and includes the package qualifier as written: in "[]data.View" the mention is "data.View" and its name is "View". |

#### TypeName

TypeName is one mention of a named type inside the text of a Type.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the identifier as written in Go. |
| `package` | string, optional | Package is the import path of the declaring package; it is absent for a builtin such as string or error. |
| `position` | [Position](#position), optional | Position is the declaration of the name; it is absent for a builtin and for a declaration muxt cannot find in the package's source files. |
| `start` | number | Start is the byte offset of the mention in the text. |
| `end` | number | End is the byte offset of the byte after the mention. |

### Function

Function is a function or method and its signature.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the identifier as written in Go. |
| `package` | string, optional | Package is the import path of the declaring package; it is absent for a builtin such as string or error. |
| `position` | [Position](#position), optional | Position is the declaration of the name; it is absent for a builtin and for a declaration muxt cannot find in the package's source files. |
| `signature` | [Type](#type) | Signature is the function's type, such as "func(ctx context.Context, id int) (User, error)". |

### Package

Package is a Go package of the module.

| Key | JSON type | Description |
|---|---|---|
| `path` | string | Path is the import path. |
| `dir` | string | Dir is the absolute directory. |

## Routes

Routes is the output of muxt --format json: the routes of each route set.

| Key | JSON type | Description |
|---|---|---|
| `schema` | number | Schema is Version. |
| `muxt_version` | string | MuxtVersion is the version of the muxt that printed the output. |
| `sets` | array of [RouteSet](#routeset) | Sets has one element per templates variable of each package run, so a run over one package has one. It is never a bare array at the top. |

### RouteSet

RouteSet is the routes of one templates variable.

| Key | JSON type | Description |
|---|---|---|
| `key` | string, optional | Key is the muxt.json packages key, an import path; it is absent when the run did not read a muxt.json. |
| `entry` | string, optional | Entry names the entry of Key as packages["KEY"][i] does; it is absent with Key. |
| `package` | [Package](#package) | Package is the package that holds the templates variable. |
| `templates_variable` | [Identifier](#identifier) | TemplatesVariable is the package-level variable that holds the parsed templates. |
| `receiver` | [Identifier](#identifier), optional | Receiver is the type the routes call methods of; it is absent when the set has none. |
| `receiver_methods` | array of [Function](#function) | ReceiverMethods are the methods of Receiver a template may call. |
| `functions` | array of [Function](#function) | Functions are the template functions of the set. |
| `routes` | array of [Route](#route) | Routes are the templates of the set whose names are routes. |
| `overrides` | array of [Override](#override), optional | Overrides are the route names defined more than once. |
| `configuration` | array of [SettingGroup](#settinggroup) | Configuration is the settings the set was generated with, grouped by where each came from. |

#### Route

Route is one template whose name is a route.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the template name as written. |
| `position` | [Position](#position) | Position is the name inside its {{define}} clause, with its end. |
| `template` | [Position](#position) | Template is the stretch of the file from the {{define}} to its {{end}}; the body of the template is that stretch. |

#### Override

Override is a route name defined twice: the later definition replaced the earlier one.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the template name defined twice. |
| `replaced` | [Position](#position) | Replaced is the definition that no longer serves the route. |
| `kept` | [Position](#position) | Kept is the definition that does. |

#### SettingGroup

SettingGroup is the settings that one source gave a route set.

| Key | JSON type | Description |
|---|---|---|
| `source` | string | Source is "flags", "defaults", "package_defaults" or the place of the muxt.json entry. |
| `file` | string, optional | File is the absolute path of the muxt.json; it is absent for flags and defaults. |
| `settings` | array of [Setting](#setting) | Settings are the values the source gave, in the order muxt reports them. |

##### Setting

Setting is one configuration value.

| Key | JSON type | Description |
|---|---|---|
| `key` | string | Key is the muxt.json key, such as "output_file". |
| `value` | any | Value is a string, a boolean or a list of strings. |

## TemplateCalls

TemplateCalls is the output of muxt list-template-calls.

| Key | JSON type | Description |
|---|---|---|
| `schema` | number | Schema is Version. |
| `muxt_version` | string | MuxtVersion is the version of the muxt that printed the output. |
| `sets` | array of [TemplateSet](#templateset) | Sets has one element per templates variable of each package run. |

### TemplateSet

TemplateSet is the template references of one templates variable.

| Key | JSON type | Description |
|---|---|---|
| `key` | string, optional | Key is the muxt.json packages key; it is absent when the run did not read a muxt.json. |
| `entry` | string, optional | Entry names the entry of Key as packages["KEY"][i] does; it is absent with Key. |
| `package` | [Package](#package) | Package is the package that holds the templates variable. |
| `templates_variable` | [Identifier](#identifier) | TemplatesVariable is the package-level variable that holds the parsed templates. |
| `templates` | array of [TemplateReferences](#templatereferences) | Templates are the templates of the set, each with its references. |

#### TemplateReferences

TemplateReferences is what one template calls, or is called by.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the template the references belong to. |
| `references` | array of [TemplateReference](#templatereference) | References are the places that call it, or that it calls. |

##### TemplateReference

TemplateReference is one {{template}} action or ExecuteTemplate call.

| Key | JSON type | Description |
|---|---|---|
| `name` | string | Name is the other template of the call: in list-template-calls the template called, in list-template-callers the template whose action makes the call. For an ExecuteTemplate call it is the name passed. |
| `kind` | string | Kind is "template" or "execute_template". |
| `position` | [Position](#position) | Position is the stretch of the reference: for a {{template}} action (or the opening clause of a {{block}}), from its "{{" to the byte after its "}}"; for an ExecuteTemplate call, the whole call expression, from its first byte to the byte after its closing parenthesis. |
| `name_position` | [Position](#position), optional | NamePosition is the stretch of the called template's name inside its quotes, in either listing: in list-template-callers it reads the enclosing template's name, not Name. It is absent when the name is not a string literal. |
| `data` | [Type](#type), optional | Data is the type the template is given. A {{template}} action with no argument gives nil, and its text is "untyped nil". It is absent when muxt does not know the type, as when the action's argument does not type check. |
| `receiver` | [Type](#type), optional | Receiver is the type of the receiver of the template data, when Data is the set's template data type, such as RoutesReceiver in "*TemplateData[RoutesReceiver, any]"; it is absent otherwise. |
| `result` | [Type](#type), optional | Result is the type of the result of the template data, such as "any" in "*TemplateData[RoutesReceiver, any]"; it is absent when Receiver is. |

## TemplateCallers

TemplateCallers is the output of muxt list-template-callers; its shape is that of TemplateCalls.

Its members are those of [TemplateCalls](#templatecalls).

## Module

Module is the output of muxt explore-module.

| Key | JSON type | Description |
|---|---|---|
| `schema` | number | Schema is Version. |
| `muxt_version` | string | MuxtVersion is the version of the muxt that printed the output. |
| `path` | string | Path is the module path. |
| `dir` | string | Dir is the absolute directory of the module. |
| `packages` | array of [ModulePackage](#modulepackage) | Packages are the packages of the module that hold a generated routes file. |

### ModulePackage

ModulePackage is a package of the module that holds a generated routes file.

| Key | JSON type | Description |
|---|---|---|
| `path` | string | Path is the import path. |
| `dir` | string | Dir is the absolute directory. |
| `generated_by` | string, optional | GeneratedBy is the muxt version recorded in the generated file. |
| `config` | [PackageConfig](#packageconfig) | Config is what the generated file says it was generated with. |
| `commands` | [PackageCommands](#packagecommands) | Commands are shell commands that run muxt on the package. |
| `external_assets` | array of [ExternalAsset](#externalasset), optional | ExternalAssets are the URLs in the package's templates that the browser fetches from another host. |

#### PackageConfig

PackageConfig is what the generated file says it was generated with.

| Key | JSON type | Description |
|---|---|---|
| `routes_function` | [Identifier](#identifier) | RoutesFunction is the function that registers the routes. |
| `receiver_interface` | [Identifier](#identifier) | ReceiverInterface is the interface the routes function takes. |
| `receiver` | [Identifier](#identifier), optional | Receiver is the type the interface was generated for; it is absent when the file does not name one. |
| `template_route_paths_type` | [Identifier](#identifier) | TemplateRoutePathsType is the type whose methods build route paths. |
| `output_htmx` | boolean, optional | OutputHTMX is true when the file was generated with --output-htmx. |
| `output_datastar` | boolean, optional | OutputDatastar is true when the file was generated with --output-datastar. |
| `logger` | boolean, optional | Logger is true when the routes function takes a logger. |
| `path_prefix` | boolean, optional | PathPrefix is true when the routes function takes a path prefix. |
| `middleware` | boolean, optional | Middleware is true when the routes function takes middleware. |

#### PackageCommands

PackageCommands is a shell command for each muxt command that takes the package, each beginning with muxt -C and the package's directory.

| Key | JSON type | Description |
|---|---|---|
| `list_routes` | string | ListRoutes lists the package's routes. |
| `calls` | string | Calls lists what each template calls. |
| `callers` | string | Callers lists what calls each template. |
| `check` | string | Check type checks the templates. |
| `generate` | string | Generate regenerates the routes file. |

#### ExternalAsset

ExternalAsset is a URL in a package's files that the browser fetches from another host.

| Key | JSON type | Description |
|---|---|---|
| `url` | string | URL is the address as written in the file. |
| `position` | [Position](#position) | Position covers the URL, from its first byte to the byte after it. |

## Mutations

Mutations is the output of muxt test-template-mutations.

| Key | JSON type | Description |
|---|---|---|
| `schema` | number | Schema is Version. |
| `muxt_version` | string | MuxtVersion is the version of the muxt that printed the output. |
| `baseline` | [Baseline](#baseline), optional | Baseline is absent when the run did not run the tests unmutated. |
| `dry_run` | boolean | DryRun is true when the run listed the mutants without running tests. |
| `seed` | number | Seed is the seed that chose the order of the mutants. |
| `templates` | number | Templates is the number of templates mutated. |
| `complexity` | number | Complexity is the number of mutable nodes in those templates. |
| `total` | number | Total is the number of mutants. |
| `killed` | number | Killed is the number of mutants a test failed on. |
| `flaky` | number, optional | Flaky counts the kills that did not repeat. |
| `missed` | number | Missed is the number of mutants every test passed on. |
| `skipped` | number | Skipped is the number of mutants that were not run. |
| `groups` | array of [Group](#group) | Groups are the templates, grouped by the call site that executes them. |
| `trimmed` | array of [Trimmed](#trimmed) | Trimmed are the templates left out of a group because another group mutates them. |
| `diff` | string, optional | Diff is the revision comparison the run was limited to. |
| `diff_error` | string, optional | DiffError is why the comparison could not be made. |
| `unchanged` | array of [Unchanged](#unchanged), optional | Unchanged are the templates --diff left out. |
| `coverage_known` | boolean, optional | CoverageKnown is whether the run knew which nodes the tests reach. |
| `unreached` | array of [Unreached](#unreached), optional | Unreached are the mutants of nodes no test reaches. |
| `include_uncovered_nodes` | boolean, optional | IncludeUncoveredNodes is whether the run mutated nodes no test reaches. |
| `note` | string, optional | Note is a sentence about the run that the numbers do not carry. |

### Baseline

Baseline is the unmutated run of the tests.

| Key | JSON type | Description |
|---|---|---|
| `passed` | boolean | Passed is whether the tests passed unmutated. |
| `seconds` | number, optional | Seconds is how long the run took. |

### Group

Group is the templates one call site executes.

| Key | JSON type | Description |
|---|---|---|
| `call_site` | [Position](#position) | CallSite is the ExecuteTemplate call. |
| `entry` | string | Entry is the template the call executes. |
| `data_type` | [Type](#type) | DataType is the type the call gives the template. |
| `templates` | array of [TemplateReport](#templatereport) | Templates are the templates the call reaches. |

#### TemplateReport

TemplateReport is the mutations of one template.

| Key | JSON type | Description |
|---|---|---|
| `template` | string | Template is the template name. |
| `file` | string | File is the absolute path of the file that holds the template. |
| `data_type` | [Type](#type) | DataType is the type the template is given. |
| `via_template_call` | boolean | ViaTemplateCall is true when the call site reaches the template through a {{template}} action, not directly. |
| `complexity` | number | Complexity is the number of mutable nodes in the template. |
| `results` | array of [Result](#result) | Results are the mutants of the template. |

##### Result

Result is what happened to one mutant.

| Key | JSON type | Description |
|---|---|---|
| `status` | string | Status is KILL, MISS or another status the test run gave; its values are data, not keys. |
| `operator` | string | Operator is the kind of change the mutant makes. |
| `position` | [Position](#position) | Position is the node the mutant changes. |
| `original` | string | Original is the text of the node. |
| `mutated` | string | Mutated is the text the mutant puts in its place. |
| `reason` | string, optional | Reason is why the mutant was skipped or failed to run. |
| `seconds` | number, optional | Seconds is how long the mutant's test run took. |

### Trimmed

Trimmed is a template a call site would have repeated, left out because another call site already mutates it.

| Key | JSON type | Description |
|---|---|---|
| `call_site` | [Position](#position) | CallSite is the call site the template was left out of. |
| `template` | string | Template is the template name. |
| `data_type` | [Type](#type) | DataType is the type the template is given. |
| `first_seen_at` | [Position](#position) | FirstSeenAt is the call site that mutates it. |

### Unchanged

Unchanged is a template --diff did not mutate.

| Key | JSON type | Description |
|---|---|---|
| `template` | string | Template is the template name. |
| `file` | string | File is the absolute path of the file that holds the template. |
| `data_type` | [Type](#type) | DataType is the type the template is given. |

### Unreached

Unreached is a mutant of a node no test reaches.

| Key | JSON type | Description |
|---|---|---|
| `template` | string | Template is the template name. |
| `file` | string | File is the absolute path of the file that holds the template. |
| `position` | [Position](#position) | Position is the node the mutant changes. |
| `operator` | string | Operator is the kind of change the mutant makes. |
| `mutated` | string | Mutated is the text the mutant puts in its place. |

<!-- schema0:end -->
