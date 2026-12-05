// Package generator runs tagman: it analyzes the packages and returns the
// tagman_gen.go of each, and those to remove.
package generator

import (
	"bytes"
	"errors"
	"fmt"
	"go/token"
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
const Filename = analysis.Filename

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
			if src, err := os.ReadFile(path); err == nil && analysis.IsGenerated(src) {
				res.Files = append(res.Files, File{Path: path})
			}
			continue
		}
		src, err := codegen.Generate(pkg, structs)
		if err != nil {
			var l diag.List
			d := l.Report(diag.Internal, token.Position{Filename: path}, "%v", err)
			d.Details = []string{"this is a bug in tagman; please report it with the code that produces it"}
			return nil, l
		}
		res.Files = append(res.Files, File{Path: path, Source: src, Types: len(structs)})
	}
	slices.SortFunc(res.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	if vdiags, err := verify(cfg.Dir, prog, res); err != nil {
		return nil, err
	} else if vdiags.HasErrors() {
		vdiags.Sort()
		return nil, vdiags
	}
	return res, nil
}

// verify type-checks the packages with their new tagman_gen.go, as the build
// will see them. An error in a generated file is a bug of tagman; one about
// Validate in the user's code is a wrong use of it, which loading tolerated
// while the methods did not exist yet. Other errors are left to the build:
// they may name code that another generator writes later.
func verify(dir string, prog *analysis.Program, res *Result) (diag.List, error) {
	overlay := make(map[string][]byte)
	generated := make(map[string]bool)
	for _, f := range res.Files {
		if f.Source != nil {
			overlay[f.Path] = f.Source
			generated[f.Path] = true
		}
	}
	// The files of the context packages, as tagman will generate them.
	byPkg := make(map[*packages.Package][]*analysis.Struct)
	for _, s := range prog.Context {
		byPkg[s.Package] = append(byPkg[s.Package], s)
	}
	for pkg, structs := range byPkg {
		if dir := packageDir(pkg); dir != "" {
			if src, err := codegen.Generate(pkg, structs); err == nil {
				overlay[filepath.Join(dir, Filename)] = src
			}
		}
	}
	var paths []string
	for _, pkg := range prog.Packages {
		paths = append(paths, pkg.PkgPath)
		dir := packageDir(pkg)
		if path := filepath.Join(dir, Filename); dir != "" && !generated[path] && prog.Overlay[path] != nil {
			overlay[path] = prog.Overlay[path] // a stale file, removed by Write
		}
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode:       packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:        dir,
		BuildFlags: []string{prog.Tags},
		Overlay:    overlay,
	}, paths...)
	if err != nil {
		return nil, fmt.Errorf("tagman: checking the generated code: %w", err)
	}
	var diags diag.List
	for _, pkg := range pkgs {
		for _, e := range pkg.Errors {
			pos := analysis.ParsePos(e.Pos)
			switch {
			case e.Kind == packages.ListError && strings.HasPrefix(e.Msg, "# "):
				// The type error again, as go list prints it.
			case generated[pos.Filename]:
				d := diags.Report(diag.Internal, pos, "the generated code does not compile: %s", e.Msg)
				d.Details = []string{"this is a bug in tagman; please report it with the code that produces it"}
			case strings.Contains(e.Msg, "Validate"):
				diags.Report(diag.CompileError, pos, "%s", e.Msg)
			}
		}
	}
	return diags, nil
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

// Status is what -check finds for a file.
type Status string

const (
	UpToDate  Status = "up-to-date"
	OutOfDate Status = "out-of-date"
	Missing   Status = "missing"
	Stale     Status = "stale" // no longer generated, and it still exists
)

// FileStatus is the status of a file that is not up to date.
type FileStatus struct {
	Path   string
	Status Status
}

// Check compares the files of r with those on disk, without writing, and
// returns those that are not up to date.
func (r *Result) Check() ([]FileStatus, error) {
	var out []FileStatus
	for _, f := range r.Files {
		current, err := os.ReadFile(f.Path)
		switch {
		case f.Source == nil && err == nil:
			out = append(out, FileStatus{f.Path, Stale})
		case f.Source == nil && errors.Is(err, os.ErrNotExist):
		case errors.Is(err, os.ErrNotExist):
			out = append(out, FileStatus{f.Path, Missing})
		case err != nil:
			return nil, err
		case !bytes.Equal(current, f.Source):
			out = append(out, FileStatus{f.Path, OutOfDate})
		}
	}
	return out, nil
}

// Write writes the files of r and removes those that tagman no longer
// generates. A file that already holds its source is left untouched, so that
// tools watching the files see no change; the others are replaced whole.
func (r *Result) Write() error {
	for _, f := range r.Files {
		var err error
		if f.Source == nil {
			if err = os.Remove(f.Path); errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		} else {
			err = writeFile(f.Path, f.Source)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// writeFile writes src at path unless the file holds it already, through a
// temporary file in the same directory that replaces it.
func writeFile(path string, src []byte) error {
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, src) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(src)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// AsDiagnostics returns the diagnostics carried by err.
func AsDiagnostics(err error) (diag.List, bool) {
	var l diag.List
	if errors.As(err, &l) {
		return l, true
	}
	return nil, false
}
