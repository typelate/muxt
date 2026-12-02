package output

import (
	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/source"
	"github.com/typelate/muxt/output/schema1"
)

// RouteSet is the routes of one templates variable of one package run, which
// is one set of the route listing's output.
type RouteSet struct {
	// Key and Entry name the muxt.json entry the run read, and are empty
	// for a run that read none.
	Key, Entry string
	// Dir is the package's directory as the run selected it.
	Dir string
	// Package is the package the variable is declared in. It holds the types
	// and the places of the definitions the routes were found in.
	Package       source.Package
	Routes        *analysis.Routes
	Configuration analysis.ConfigurationReport
}

// Routes is what muxt prints with --format json.
func Routes(m Meta, sets []RouteSet) schema1.Routes {
	out := schema1.Routes{Schema: schema1.Version, MuxtVersion: m.MuxtVersion, Sets: make([]schema1.RouteSet, len(sets))}
	for i, set := range sets {
		out.Sets[i] = routeSet(set)
	}
	return out
}

func routeSet(set RouteSet) schema1.RouteSet {
	routes := set.Routes
	out := schema1.RouteSet{
		Key:               set.Key,
		Entry:             set.Entry,
		Package:           schema1.Package{Path: set.Package.Types.Path(), Dir: set.Dir},
		TemplatesVariable: templatesVariable(set.Package, routes.Variable),
		ReceiverMethods:   make([]schema1.Function, len(routes.ReceiverMethods)),
		Functions:         make([]schema1.Function, len(routes.Functions)),
		Routes:            make([]schema1.Route, len(routes.Definitions)),
		Configuration:     configuration(set.Configuration),
	}
	if routes.Receiver != nil {
		receiver := Identifier(set.Package, routes.Receiver.Obj())
		out.Receiver = &receiver
	}
	// A signature's text is what the text listing prints, so its types are
	// written with no qualifier: every package is its import path.
	for i, m := range routes.ReceiverMethods {
		out.ReceiverMethods[i] = schema1.Function{Identifier: Identifier(set.Package, m.Func), Signature: NewType(set.Package, m.Func.Type(), nil)}
	}
	variable := variableNamed(set.Package, routes.Variable)
	// A function map holds no declaration of its own: a template function is
	// declared where the name in its FuncMap key begins, in the package that
	// holds the key, and a builtin has neither.
	for i, f := range routes.Functions {
		function := schema1.Function{Identifier: schema1.Identifier{Name: f.Name}, Signature: NewType(set.Package, f.Type, nil)}
		if pos, ok := variable.FuncPositions[f.Name]; ok {
			p := Position(pos)
			function.Position = &p
			// A function map is read from the described package's own
			// source, so that package holds the key.
			function.Package = set.Package.Types.Path()
		}
		out.Functions[i] = function
	}
	for i, def := range routes.Definitions {
		out.Routes[i] = route(variable, def.String)
	}
	for _, o := range routes.Overrides {
		out.Overrides = append(out.Overrides, schema1.Override{Name: o.Name, Replaced: Position(o.Replaced), Kept: Position(o.Kept)})
	}
	return out
}

func variableNamed(pkg source.Package, name string) source.Variable {
	for _, v := range pkg.Variables {
		if v.Name == name {
			return v
		}
	}
	return source.Variable{}
}

// route is the route of the template called name. A template whose source is
// unknown has no position.
//
// Position is the name without its quotes. Template runs from the define
// clause to the clause that closes it; a template with no define clause is
// the text its Define span covers.
func route(variable source.Variable, name string) schema1.Route {
	out := schema1.Route{Name: name}
	def, ok := variable.Definitions[name]
	if !ok {
		return out
	}
	if def.NameSpan.IsValid() {
		out.Position = Span(def.NameSpan.Position, def.NameSpan.End)
	}
	if def.End.IsValid() {
		out.Template = Span(def.Define.Position, def.End.End)
	} else {
		out.Template = Span(def.Define.Position, def.Define.End)
	}
	return out
}

func configuration(report analysis.ConfigurationReport) []schema1.SettingGroup {
	groups := make([]schema1.SettingGroup, len(report))
	for i, group := range report {
		settings := make([]schema1.Setting, len(group.Settings))
		for j, line := range group.Settings {
			settings[j] = schema1.Setting{Key: line.Key, Value: line.Value.Any()}
		}
		groups[i] = schema1.SettingGroup{Source: group.Source, File: group.File, Settings: settings}
	}
	return groups
}
