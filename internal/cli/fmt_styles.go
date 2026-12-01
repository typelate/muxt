package cli

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/typelate/htt"

	htmlanalysis "github.com/typelate/muxt/internal/analysis/html"
	"github.com/typelate/muxt/internal/generate"
	"github.com/typelate/muxt/internal/muxt"
)

// formatStyles is the author CSS muxt fmt classifies files with: the
// <style> elements of files and context, and the stylesheets they link to
// or import through the static assets routes the generated files in wd
// record, read from disk. Without a loaded package no route is known, so
// any stylesheet link is missing, and the author CSS is not known to be
// complete. unread names each sheet that could not be read, so the caller
// can say why elements are left as written; a missing import is placed in
// the sheet's file, as an absolute path.
func formatStyles(wd string, packageLoaded bool, files, context []*htt.Tree) (htmlanalysis.WhitespaceOptions, []htmlanalysis.UnreadSheet, error) {
	var assets []htmlanalysis.StaticAssets
	if packageLoaded {
		configs, err := recordedStaticAssets(wd)
		if err != nil {
			return htmlanalysis.WhitespaceOptions{}, nil, err
		}
		for _, config := range configs {
			prefix := generate.StaticAssetsPrefix(config.StaticAssetsPath)
			directory := filepath.Join(wd, filepath.FromSlash(config.StaticAssetsDirectory))
			assets = append(assets, htmlanalysis.StaticAssets{
				Prefix:     prefix,
				PathMethod: muxt.StaticAssetsPathIdentifier(prefix),
				Files:      os.DirFS(directory),
				Directory:  directory,
			})
		}
	}
	sheets, unread, err := htmlanalysis.ResolveStylesheets(slices.Concat(files, context), assets)
	if err != nil {
		return htmlanalysis.WhitespaceOptions{}, nil, err
	}
	return htmlanalysis.WhitespaceOptions{
		Context:        context,
		Sheets:         sheets,
		AuthorCSSKnown: packageLoaded,
		MissingSheets:  len(unread) > 0,
	}, unread, nil
}
