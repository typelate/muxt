// Package schema0 holds the structures the muxt command prints with
// --format json. Decode a command's standard output into the type named
// for it: Routes for muxt, TemplateCalls for muxt list-template-calls,
// TemplateCallers for muxt list-template-callers, Module for muxt
// explore-module and Mutations for muxt test-template-mutations.
//
// Every key is snake_case. The commands build and encode these types, so the
// structures and the output cannot disagree.
//
// Schema 0 may change in any muxt release until muxt reaches version 1. A
// release that changes it says so in its notes. MuxtVersion names the release
// that printed an output.
package schema0

// Version is the schema number every output of this package carries, as the
// value of its "schema" member.
const Version = 0

// Position is a place in a file, or a stretch of it when the end is set.
type Position struct {
	// File is the absolute path of the file.
	File string `json:"file"`
	// Line is 1-based.
	Line int `json:"line"`
	// Column is 1-based and counts bytes, not runes.
	Column int `json:"column"`
	// Offset is the 0-based byte offset in the file.
	Offset int `json:"offset"`
	// EndLine is the line of the end of a stretch; it is set with EndColumn
	// and EndOffset.
	EndLine int `json:"end_line,omitzero"`
	// EndColumn is the column of the byte after the stretch.
	EndColumn int `json:"end_column,omitzero"`
	// EndOffset is the byte offset of the byte after the stretch.
	EndOffset int `json:"end_offset,omitzero"`
}

// Identifier is a Go identifier and where it is declared.
type Identifier struct {
	// Name is the identifier as written in Go.
	Name string `json:"name"`
	// Package is the import path of the declaring package; it is absent for
	// a builtin such as string or error.
	Package string `json:"package,omitzero"`
	// Position is the declaration of the name; it is absent for a builtin
	// and for a declaration muxt cannot find in the package's source files.
	Position *Position `json:"position,omitzero"`
}

// Type is a Go type as text, with each mention of a named type in it.
type Type struct {
	// Text is the type as Go writes it, such as "*TemplateData[*Server, []Row]".
	Text string `json:"text"`
	// Names has one element per mention, in the order of Text. A mention
	// runs from Start to End in Text and includes the package qualifier as
	// written: in "[]data.View" the mention is "data.View" and its name is
	// "View".
	Names []TypeName `json:"names,omitzero"`
}

// TypeName is one mention of a named type inside the text of a Type.
type TypeName struct {
	Identifier
	// Start is the byte offset of the mention in the text.
	Start int `json:"start"`
	// End is the byte offset of the byte after the mention.
	End int `json:"end"`
}

// Function is a function or method and its signature.
type Function struct {
	Identifier
	// Signature is the function's type, such as
	// "func(ctx context.Context, id int) (User, error)".
	Signature Type `json:"signature"`
}

// Package is a Go package of the module.
type Package struct {
	// Path is the import path.
	Path string `json:"path"`
	// Dir is the absolute directory.
	Dir string `json:"dir"`
}

// Routes is the output of muxt --format json: the routes of each route set.
type Routes struct {
	// Schema is Version.
	Schema int `json:"schema"`
	// MuxtVersion is the version of the muxt that printed the output.
	MuxtVersion string `json:"muxt_version"`
	// Sets has one element per templates variable of each package run, so a
	// run over one package has one. It is never a bare array at the top.
	Sets []RouteSet `json:"sets"`
}

// RouteSet is the routes of one templates variable.
type RouteSet struct {
	// Key is the muxt.json packages key, an import path; it is absent when
	// the run did not read a muxt.json.
	Key string `json:"key,omitzero"`
	// Entry names the entry of Key as packages["KEY"][i] does; it is absent
	// with Key.
	Entry string `json:"entry,omitzero"`
	// Package is the package that holds the templates variable.
	Package Package `json:"package"`
	// TemplatesVariable is the package-level variable that holds the
	// parsed templates.
	TemplatesVariable Identifier `json:"templates_variable"`
	// Receiver is the type the routes call methods of; it is absent when the
	// set has none.
	Receiver *Identifier `json:"receiver,omitzero"`
	// ReceiverMethods are the methods of Receiver a template may call.
	ReceiverMethods []Function `json:"receiver_methods"`
	// Functions are the template functions of the set.
	Functions []Function `json:"functions"`
	// Routes are the templates of the set whose names are routes.
	Routes []Route `json:"routes"`
	// Overrides are the route names defined more than once.
	Overrides []Override `json:"overrides,omitzero"`
	// Configuration is the settings the set was generated with, grouped by
	// where each came from.
	Configuration []SettingGroup `json:"configuration"`
}

// Route is one template whose name is a route.
type Route struct {
	// Name is the template name as written.
	Name string `json:"name"`
	// Position is the name inside its {{define}} clause, with its end.
	Position Position `json:"position"`
	// Template is the stretch of the file from the {{define}} to its {{end}};
	// the body of the template is that stretch.
	Template Position `json:"template"`
}

// Override is a route name defined twice: the later definition replaced the
// earlier one.
type Override struct {
	// Name is the template name defined twice.
	Name string `json:"name"`
	// Replaced is the definition that no longer serves the route.
	Replaced Position `json:"replaced"`
	// Kept is the definition that does.
	Kept Position `json:"kept"`
}

// SettingGroup is the settings that one source gave a route set.
type SettingGroup struct {
	// Source is "flags", "defaults", "package_defaults" or the place of the
	// muxt.json entry.
	Source string `json:"source"`
	// File is the absolute path of the muxt.json; it is absent for flags and
	// defaults.
	File string `json:"file,omitzero"`
	// Settings are the values the source gave, in the order muxt reports
	// them.
	Settings []Setting `json:"settings"`
}

// Setting is one configuration value.
type Setting struct {
	// Key is the muxt.json key, such as "output_file".
	Key string `json:"key"`
	// Value is a string, a boolean or a list of strings.
	Value any `json:"value"`
}

// TemplateCalls is the output of muxt list-template-calls.
type TemplateCalls struct {
	// Schema is Version.
	Schema int `json:"schema"`
	// MuxtVersion is the version of the muxt that printed the output.
	MuxtVersion string `json:"muxt_version"`
	// Sets has one element per templates variable of each package run.
	Sets []TemplateSet `json:"sets"`
}

// TemplateCallers is the output of muxt list-template-callers; its shape is
// that of TemplateCalls.
type TemplateCallers TemplateCalls

// TemplateSet is the template references of one templates variable.
type TemplateSet struct {
	// Key is the muxt.json packages key; it is absent when the run did not
	// read a muxt.json.
	Key string `json:"key,omitzero"`
	// Entry names the entry of Key as packages["KEY"][i] does; it is absent
	// with Key.
	Entry string `json:"entry,omitzero"`
	// Package is the package that holds the templates variable.
	Package Package `json:"package"`
	// TemplatesVariable is the package-level variable that holds the
	// parsed templates.
	TemplatesVariable Identifier `json:"templates_variable"`
	// Templates are the templates of the set, each with its references.
	Templates []TemplateReferences `json:"templates"`
}

// TemplateReferences is what one template calls, or is called by.
type TemplateReferences struct {
	// Name is the template the references belong to.
	Name string `json:"name"`
	// References are the places that call it, or that it calls.
	References []TemplateReference `json:"references"`
}

// TemplateReference is one {{template}} action or ExecuteTemplate call.
type TemplateReference struct {
	// Name is the other template of the call: in list-template-calls the
	// template called, in list-template-callers the template whose action
	// makes the call. For an ExecuteTemplate call it is the name passed.
	Name string `json:"name"`
	// Kind is "template" or "execute_template".
	Kind string `json:"kind"`
	// Position is the stretch of the reference: for a {{template}} action
	// (or the opening clause of a {{block}}), from its "{{" to the byte after
	// its "}}"; for an ExecuteTemplate call, the whole call expression, from
	// its first byte to the byte after its closing parenthesis.
	Position Position `json:"position"`
	// NamePosition is the stretch of the called template's name inside its
	// quotes, in either listing: in list-template-callers it reads the
	// enclosing template's name, not Name. It is absent when the name is not
	// a string literal.
	NamePosition *Position `json:"name_position,omitzero"`
	// Data is the type the template is given. A {{template}} action with no
	// argument gives nil, and its text is "untyped nil". It is absent when
	// muxt does not know the type, as when the action's argument does not
	// type check.
	Data *Type `json:"data,omitzero"`
	// Receiver is the type of the receiver of the template data, when Data is
	// the set's template data type, such as RoutesReceiver in
	// "*TemplateData[RoutesReceiver, any]"; it is absent otherwise.
	Receiver *Type `json:"receiver,omitzero"`
	// Result is the type of the result of the template data, such as "any" in
	// "*TemplateData[RoutesReceiver, any]"; it is absent when Receiver is.
	Result *Type `json:"result,omitzero"`
}

// Module is the output of muxt explore-module.
type Module struct {
	// Schema is Version.
	Schema int `json:"schema"`
	// MuxtVersion is the version of the muxt that printed the output.
	MuxtVersion string `json:"muxt_version"`
	// Path is the module path.
	Path string `json:"path"`
	// Dir is the absolute directory of the module.
	Dir string `json:"dir"`
	// Packages are the packages of the module that hold a generated routes
	// file.
	Packages []ModulePackage `json:"packages"`
}

// ModulePackage is a package of the module that holds a generated routes file.
type ModulePackage struct {
	Package
	// GeneratedBy is the muxt version recorded in the generated file.
	GeneratedBy string `json:"generated_by,omitzero"`
	// Config is what the generated file says it was generated with.
	Config PackageConfig `json:"config"`
	// Commands are shell commands that run muxt on the package.
	Commands PackageCommands `json:"commands"`
	// ExternalAssets are the URLs in the package's templates that the
	// browser fetches from another host.
	ExternalAssets []ExternalAsset `json:"external_assets,omitzero"`
}

// PackageConfig is what the generated file says it was generated with.
type PackageConfig struct {
	// RoutesFunction is the function that registers the routes.
	RoutesFunction Identifier `json:"routes_function"`
	// ReceiverInterface is the interface the routes function takes.
	ReceiverInterface Identifier `json:"receiver_interface"`
	// Receiver is the type the interface was generated for; it is absent when
	// the file does not name one.
	Receiver *Identifier `json:"receiver,omitzero"`
	// TemplateRoutePathsType is the type whose methods build route paths.
	TemplateRoutePathsType Identifier `json:"template_route_paths_type"`
	// OutputHTMX is true when the file was generated with --output-htmx.
	OutputHTMX bool `json:"output_htmx,omitzero"`
	// OutputDatastar is true when the file was generated with
	// --output-datastar.
	OutputDatastar bool `json:"output_datastar,omitzero"`
	// Logger is true when the routes function takes a logger.
	Logger bool `json:"logger,omitzero"`
	// PathPrefix is true when the routes function takes a path prefix.
	PathPrefix bool `json:"path_prefix,omitzero"`
	// Middleware is true when the routes function takes middleware.
	Middleware bool `json:"middleware,omitzero"`
}

// PackageCommands is a shell command for each muxt command that takes the
// package, each beginning with muxt -C and the package's directory.
type PackageCommands struct {
	// ListRoutes lists the package's routes.
	ListRoutes string `json:"list_routes"`
	// Calls lists what each template calls.
	Calls string `json:"calls"`
	// Callers lists what calls each template.
	Callers string `json:"callers"`
	// Check type checks the templates.
	Check string `json:"check"`
	// Generate regenerates the routes file.
	Generate string `json:"generate"`
}

// ExternalAsset is a URL in a package's files that the browser fetches from
// another host.
type ExternalAsset struct {
	// URL is the address as written in the file.
	URL string `json:"url"`
	// Position covers the URL, from its first byte to the byte after it.
	Position Position `json:"position"`
}

// Mutations is the output of muxt test-template-mutations.
type Mutations struct {
	// Schema is Version.
	Schema int `json:"schema"`
	// MuxtVersion is the version of the muxt that printed the output.
	MuxtVersion string `json:"muxt_version"`
	// Baseline is absent when the run did not run the tests unmutated.
	Baseline Baseline `json:"baseline,omitzero"`
	// DryRun is true when the run listed the mutants without running tests.
	DryRun bool `json:"dry_run"`
	// Seed is the seed that chose the order of the mutants.
	Seed uint64 `json:"seed"`
	// Templates is the number of templates mutated.
	Templates int `json:"templates"`
	// Complexity is the number of mutable nodes in those templates.
	Complexity int `json:"complexity"`
	// Total is the number of mutants.
	Total int `json:"total"`
	// Killed is the number of mutants a test failed on.
	Killed int `json:"killed"`
	// Flaky counts the kills that did not repeat.
	Flaky int `json:"flaky,omitzero"`
	// Missed is the number of mutants every test passed on.
	Missed int `json:"missed"`
	// Skipped is the number of mutants that were not run.
	Skipped int `json:"skipped"`
	// Groups are the templates, grouped by the call site that executes them.
	Groups []Group `json:"groups"`
	// Trimmed are the templates left out of a group because another group
	// mutates them.
	Trimmed []Trimmed `json:"trimmed"`
	// Diff is the revision comparison the run was limited to.
	Diff string `json:"diff,omitzero"`
	// DiffError is why the comparison could not be made.
	DiffError string `json:"diff_error,omitzero"`
	// Unchanged are the templates --diff left out.
	Unchanged []Unchanged `json:"unchanged,omitzero"`
	// CoverageKnown is whether the run knew which nodes the tests reach.
	CoverageKnown bool `json:"coverage_known,omitzero"`
	// Unreached are the mutants of nodes no test reaches.
	Unreached []Unreached `json:"unreached,omitzero"`
	// IncludeUncoveredNodes is whether the run mutated nodes no test reaches.
	IncludeUncoveredNodes bool `json:"include_uncovered_nodes,omitzero"`
	// Note is a sentence about the run that the numbers do not carry.
	Note string `json:"note,omitzero"`
}

// Baseline is the unmutated run of the tests.
type Baseline struct {
	// Passed is whether the tests passed unmutated.
	Passed bool `json:"passed"`
	// Seconds is how long the run took.
	Seconds float64 `json:"seconds,omitzero"`
}

// Unchanged is a template --diff did not mutate.
type Unchanged struct {
	// Template is the template name.
	Template string `json:"template"`
	// File is the absolute path of the file that holds the template.
	File string `json:"file"`
	// DataType is the type the template is given.
	DataType Type `json:"data_type"`
}

// Group is the templates one call site executes.
type Group struct {
	// CallSite is the ExecuteTemplate call.
	CallSite Position `json:"call_site"`
	// Entry is the template the call executes.
	Entry string `json:"entry"`
	// DataType is the type the call gives the template.
	DataType Type `json:"data_type"`
	// Templates are the templates the call reaches.
	Templates []TemplateReport `json:"templates"`
}

// TemplateReport is the mutations of one template.
type TemplateReport struct {
	// Template is the template name.
	Template string `json:"template"`
	// File is the absolute path of the file that holds the template.
	File string `json:"file"`
	// DataType is the type the template is given.
	DataType Type `json:"data_type"`
	// ViaTemplateCall is true when the call site reaches the template
	// through a {{template}} action, not directly.
	ViaTemplateCall bool `json:"via_template_call"`
	// Complexity is the number of mutable nodes in the template.
	Complexity int `json:"complexity"`
	// Results are the mutants of the template.
	Results []Result `json:"results"`
}

// Result is what happened to one mutant.
type Result struct {
	// Status is KILL, MISS or another status the test run gave; its values
	// are data, not keys.
	Status string `json:"status"`
	// Operator is the kind of change the mutant makes.
	Operator string `json:"operator"`
	// Position is the node the mutant changes.
	Position Position `json:"position"`
	// Original is the text of the node.
	Original string `json:"original"`
	// Mutated is the text the mutant puts in its place.
	Mutated string `json:"mutated"`
	// Reason is why the mutant was skipped or failed to run.
	Reason string `json:"reason,omitzero"`
	// Seconds is how long the mutant's test run took.
	Seconds float64 `json:"seconds,omitzero"`
}

// Trimmed is a template a call site would have repeated, left out because
// another call site already mutates it.
type Trimmed struct {
	// CallSite is the call site the template was left out of.
	CallSite Position `json:"call_site"`
	// Template is the template name.
	Template string `json:"template"`
	// DataType is the type the template is given.
	DataType Type `json:"data_type"`
	// FirstSeenAt is the call site that mutates it.
	FirstSeenAt Position `json:"first_seen_at"`
}

// Unreached is a mutant of a node no test reaches.
type Unreached struct {
	// Template is the template name.
	Template string `json:"template"`
	// File is the absolute path of the file that holds the template.
	File string `json:"file"`
	// Position is the node the mutant changes.
	Position Position `json:"position"`
	// Operator is the kind of change the mutant makes.
	Operator string `json:"operator"`
	// Mutated is the text the mutant puts in its place.
	Mutated string `json:"mutated"`
}
