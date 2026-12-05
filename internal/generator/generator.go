// Package generator runs tagman: it analyzes the packages and returns the
// tagman_gen.go of each, and those to remove.
package generator

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/gucodero/tagman/internal/analysis"
	"github.com/gucodero/tagman/internal/codegen"
	"github.com/gucodero/tagman/internal/diag"
)

// Filename is the name of the generated file of each package.
const Filename = "tagman_gen.go"

// Config says what to analyze.
type Config struct {
	// Dir is the directory in which Patterns are resolved.
	Dir      string
	Patterns []string
	Tags     []string
}

// File is a file that tagman writes, or removes when Source is nil: a
// tagman_gen.go of a package that no longer has types to validate.
type File struct {
	Path   string
	Source []byte
	// Types is the number of Validate methods in it.
	Types int
}

// Result is the outcome of a run.
type Result struct {
	// Files are sorted by path.
	Files []File
	// Warnings are diagnostics that do not stop generation.
	Warnings diag.List
}

// Run analyzes the packages of cfg. Problems in the user's code are returned
// as a diag.List error.
func Run(cfg Config) (*Result, error) {
	prog, diags, err := analysis.Load(analysis.Config{Dir: cfg.Dir, Patterns: cfg.Patterns, Tags: cfg.Tags})
	if err != nil {
		return nil, err
	}
	diags.Sort()
	if diags.HasErrors() {
		return nil, diags
	}
	byPkg := make(map[*packages.Package][]*analysis.Struct)
	for _, s := range prog.Structs {
		byPkg[s.Package] = append(byPkg[s.Package], s)
	}
	res := &Result{Warnings: diags}
	for _, pkg := range prog.Packages {
		dir := packageDir(pkg)
		if dir == "" {
			continue
		}
		path := filepath.Join(dir, Filename)
		structs := byPkg[pkg]
		if len(structs) == 0 {
			if src, err := os.ReadFile(path); err == nil && codegen.IsGenerated(src) {
				res.Files = append(res.Files, File{Path: path})
			}
			continue
		}
		src, err := codegen.Generate(pkg, structs)
		if err != nil {
			return nil, err
		}
		res.Files = append(res.Files, File{Path: path, Source: src, Types: len(structs)})
	}
	slices.SortFunc(res.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return res, nil
}

// packageDir is the directory of pkg, or "" if it has no files.
func packageDir(pkg *packages.Package) string {
	for _, list := range [][]string{pkg.GoFiles, pkg.CompiledGoFiles, pkg.IgnoredFiles} {
		if len(list) > 0 {
			return filepath.Dir(list[0])
		}
	}
	return ""
}

// Write writes the files of r and removes those that tagman no longer
// generates.
func (r *Result) Write() error {
	for _, f := range r.Files {
		var err error
		if f.Source == nil {
			if err = os.Remove(f.Path); errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		} else {
			err = os.WriteFile(f.Path, f.Source, 0o644)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// AsDiagnostics returns the diagnostics carried by err.
func AsDiagnostics(err error) (diag.List, bool) {
	var l diag.List
	if errors.As(err, &l) {
		return l, true
	}
	return nil, false
}
