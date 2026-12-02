package cli

import (
	"errors"
	"fmt"
	"io"
	"log"

	"github.com/spf13/cobra"

	"github.com/typelate/muxt/internal/diagnostic"
	"github.com/typelate/muxt/internal/muxt"
	"github.com/typelate/muxt/internal/output"
)

// warnPartialAST says when the checks that follow ran against source the
// parser could not fully read.
//
// muxt is not the gate on a package compiling -- go build is -- and its
// template checks are worth running on broken Go, so this does not stop
// the command. What it stops is the silence: without it, a package go
// build rejects gets the same clean output as one that passes.
func warnPartialAST(logger *log.Logger, hasParseErrors bool) {
	if logger == nil || !hasParseErrors {
		return
	}
	logger.Print(warningLine(diagnostic.Diagnostic{
		Severity: diagnostic.Warning,
		Message:  "package has syntax errors, so these checks ran against a partial AST",
		Fix:      "run go build for the full picture",
	}))
}

// checkFailure reports why muxt check could not finish: a multi-line
// error prints as its own diagram and is returned as it is, and anything
// else -- a package that would not load, a templates variable that does
// not evaluate -- is returned as a fail line.
func checkFailure(cmd *cobra.Command, err error) error {
	if printMultiLineError(cmd, err) {
		return err
	}
	return fmt.Errorf("fail: %s", err)
}

// printMultiLineError renders err's verbose form to stderr — an
// "Error:" heading then the multi-line rendering (markers, positions,
// one location per line) — and silences cobra's inline prefix so every
// path-first line stays clickable. It reports whether err had a
// multi-line form.
func printMultiLineError(cmd *cobra.Command, err error) bool {
	multiLine, ok := errors.AsType[muxt.MultiLineError](err)
	if !ok {
		return false
	}
	cmd.SilenceErrors = true
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Error:")
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), multiLine.MultiLineError())
	return true
}

// checkFormat rejects a --format a command cannot write, so a command
// refuses it before loading anything rather than after its work is done.
func checkFormat(cmd *cobra.Command) error {
	format, err := cmd.Flags().GetString("format")
	if err != nil {
		return err
	}
	switch format {
	case "text", "json":
		return nil
	default:
		return fmt.Errorf("unknown format: %s", format)
	}
}

// writeText writes result as text. A command writes its --format json result
// with writeJSON, the command/schema0 value it built, and never gets here.
func writeText(cmd *cobra.Command, w io.Writer, result io.WriterTo) error {
	format, err := cmd.Flags().GetString("format")
	if err != nil {
		return err
	}
	switch format {
	case "text":
		_, err := result.WriteTo(w)
		return err
	default:
		return fmt.Errorf("unknown format: %s", format)
	}
}

// writeJSON writes v, one of the command/schema0 types, as the command's whole
// --format json output.
func writeJSON(cmd *cobra.Command, v any) error {
	buf, err := output.Encode(v)
	if err != nil {
		return err
	}
	_, err = cmd.OutOrStdout().Write(buf)
	return err
}

// metaFor is what every JSON output states about the run, from the version
// func commands was given. A binary without a version is a development build.
func metaFor(version func() (string, bool)) output.Meta {
	v, ok := version()
	if !ok {
		v = "(devel)"
	}
	return output.Meta{MuxtVersion: v}
}

// isJSON reports whether cmd was asked for --format json.
func isJSON(cmd *cobra.Command) (bool, error) {
	format, err := cmd.Flags().GetString("format")
	return format == "json", err
}

// jsonSets gathers the sets of a listing run for --format json, whose output is
// one object however many packages the run lists: several top-level values are
// not a document a JSON parser reads. The sets are written after the last
// package, so a run that fails writes nothing. In text the run writes each
// package as it is listed, and the collector does nothing.
type jsonSets[T any] struct {
	enabled bool
	sets    []T
}

// newJSONSets reads the format of cmd.
func newJSONSets[T any](cmd *cobra.Command) (*jsonSets[T], error) {
	enabled, err := isJSON(cmd)
	if err != nil {
		return nil, err
	}
	return &jsonSets[T]{enabled: enabled}, nil
}

// collect keeps what build makes for write and reports whether it did. In text
// it does neither, and build is not called, so a caller that gets false writes
// the package as text at once.
func (c *jsonSets[T]) collect(build func() []T) bool {
	if !c.enabled {
		return false
	}
	c.sets = append(c.sets, build()...)
	return true
}

// write writes the sets, as the object encode makes of them, when the run is
// in JSON.
func (c *jsonSets[T]) write(cmd *cobra.Command, encode func([]T) any) error {
	if !c.enabled {
		return nil
	}
	return writeJSON(cmd, encode(c.sets))
}
