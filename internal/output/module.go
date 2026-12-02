package output

import (
	"cmp"
	"go/token"
	"strings"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/analysis"
)

// Module is what muxt explore-module prints with --format json.
//
// explore-module loads no types, so an identifier's position is where parsing
// the module's files found its declaration. It is absent for a receiver in a
// package outside the module, for a paths type a hub declares, and for a name
// no file declares.
func Module(m Meta, mod *analysis.Module) schema0.Module {
	packages := make([]schema0.ModulePackage, len(mod.Packages))
	for i, p := range mod.Packages {
		packages[i] = modulePackage(p)
	}
	return schema0.Module{
		Schema:      schema0.Version,
		MuxtVersion: m.MuxtVersion,
		Path:        mod.ModulePath,
		Dir:         mod.ModuleDir,
		Packages:    packages,
	}
}

func modulePackage(p analysis.PackageInfo) schema0.ModulePackage {
	var assets []schema0.ExternalAsset
	for _, a := range p.ExternalAssets {
		assets = append(assets, schema0.ExternalAsset{
			URL: a.URL,
			Position: schema0.Position{
				File: a.File, Line: a.Line, Column: a.StartCol, Offset: a.Offset,
				EndLine: a.EndLine, EndColumn: a.EndCol, EndOffset: a.EndOffset,
			},
		})
	}
	return schema0.ModulePackage{
		Package:     schema0.Package{Path: p.Path, Dir: p.Dir},
		GeneratedBy: p.MuxtVersion,
		Config:      packageConfig(p),
		Commands: schema0.PackageCommands{
			ListRoutes: p.Commands.ListRoutes,
			Calls:      p.Commands.Calls,
			Callers:    p.Commands.Callers,
			Check:      p.Commands.Check,
			Generate:   p.Commands.Generate,
		},
		ExternalAssets: assets,
	}
}

func packageConfig(p analysis.PackageInfo) schema0.PackageConfig {
	c, d := p.Config, p.Declarations
	config := schema0.PackageConfig{
		RoutesFunction:         declared(c.RoutesFunction, p.Path, d.RoutesFunction),
		ReceiverInterface:      declared(c.ReceiverInterface, p.Path, d.ReceiverInterface),
		TemplateRoutePathsType: declared(c.TemplateRoutePathsType, p.Path, d.TemplateRoutePathsType),
		OutputHTMX:             c.OutputHTMX,
		OutputDatastar:         c.OutputDatastar,
		Logger:                 c.Logger,
		PathPrefix:             c.PathPrefix,
		Middleware:             c.Middleware,
	}
	// A paths type a hub declares is written with the hub's package name, which
	// is not an import path: the identifier is its text alone.
	if strings.Contains(c.TemplateRoutePathsType, ".") {
		config.TemplateRoutePathsType = schema0.Identifier{Name: c.TemplateRoutePathsType}
	}
	if c.ReceiverType != "" || c.ReceiverPackage != "" {
		receiver := declared(c.ReceiverType, cmp.Or(c.ReceiverPackage, p.Path), d.Receiver)
		config.Receiver = &receiver
	}
	return config
}

// declared is the identifier name of package pkg, with the place of its
// declaration when the parse of the package's files found it.
func declared(name, pkg string, at token.Position) schema0.Identifier {
	id := schema0.Identifier{Name: name, Package: pkg}
	if at.IsValid() {
		pos := Position(at)
		id.Position = &pos
	}
	return id
}
