// Package gen runs tagman as a library, as its command does: it analyzes
// packages and returns the tagman_gen.go of each, the diagnostics, and a
// description of what it generated. Other generators, such as netman's, use
// it to chain their output in memory before writing anything:
//
//	res, err := gen.Run(ctx, gen.Config{Dir: dir, Patterns: []string{"./..."}})
//	if err != nil { ... }      // the environment failed: no go command, cancelled
//	if !res.OK() { ... }       // problems in the code: res.Diagnostics
//	next := res.Overlay()      // for the next generator
//	err = res.Write()
package gen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/gucodero/tagman/internal/analysis"
	"github.com/gucodero/tagman/internal/codegen"
	"github.com/gucodero/tagman/internal/diag"
)

const (
	// Filename is the name of the generated file of each package.
	Filename = analysis.Filename
	// Header is the first line of every generated file.
	Header = analysis.Header
)

// IsGenerated reports whether src is the source of a file that tagman
// generated: it starts with the line Header. A file named Filename for
// which it holds is one that tagman overwrites, removes, and leaves out
// while it analyzes.
func IsGenerated(src []byte) bool { return analysis.IsGenerated(src) }

// Config says what to analyze.
type Config struct {
	// Dir is the directory in which Patterns are resolved; "" is the
	// current one. No patterns means ".".
	Dir      string
	Patterns []string
	// Tags are build tags, added to those of GOFLAGS.
	Tags []string
	// Overlay holds files that are not written yet, by absolute path: the
	// output of a generator that ran before, which tagman sees as if it were
	// on disk.
	Overlay map[string][]byte
	// NoVerify skips compiling the packages with the generated code, for a
	// caller that compiles once after all of its generators.
	NoVerify bool
	// Pending reports whether name, an identifier that the code uses and
	// nothing declares yet, is declared by a file that another generator
	// writes after tagman. The "undefined" errors of the names it accepts
	// are not reported, while analyzing or verifying; every other error is,
	// as with nil, which accepts none. name is as the compiler writes it:
	// alone ("newmanStart") or, for an identifier of another package, after
	// the name that the file gives to that package ("users.NewController").
	// It may be called more than once for a name.
	//
	// It is for a program that runs tagman before the generator that
	// declares those identifiers, and compiles the packages once all of
	// them ran: tagman cannot tell a pending identifier from a misspelled
	// one that Pending accepts. A field with a validate tag whose type uses
	// a pending identifier is an error (TM004), because tagman does not
	// know the type yet; without a tag, the field is not validated.
	Pending func(name string) bool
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
	// Files are sorted by path. They are empty when there are errors.
	Files []File
	// Diagnostics are the problems found in the code, errors and warnings,
	// sorted by position.
	Diagnostics Diagnostics
	// Program describes the generated methods; it is nil when there are
	// errors.
	Program *Program
}

// OK reports whether there are no errors, so Files can be written.
func (r *Result) OK() bool { return !r.Diagnostics.HasErrors() }

// Overlay returns the files of r for the Overlay of the next generator: the
// new sources, and the files to remove as Go files with only their package
// clause, which the go command reads as empty.
func (r *Result) Overlay() map[string][]byte {
	out := make(map[string][]byte, len(r.Files))
	for _, f := range r.Files {
		if f.Source != nil {
			out[f.Path] = f.Source
		} else if src, err := os.ReadFile(f.Path); err == nil {
			out[f.Path] = packageClause(src)
		}
	}
	return out
}

// packageClause returns the package clause of a generated file.
func packageClause(src []byte) []byte {
	for line := range bytes.Lines(src) {
		if name, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("package ")); ok {
			return fmt.Appendf(nil, "package %s\n", name)
		}
	}
	return nil
}

// Run analyzes the packages of cfg and generates their files. It returns an
// error only when it cannot run, as when the go command fails or ctx is
// cancelled; problems in the code are in the Diagnostics of the Result.
func Run(ctx context.Context, cfg Config) (*Result, error) {
	if cfg.Dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		cfg.Dir = wd
	}
	prog, diags, err := analysis.Load(analysis.Config{
		Context: ctx, Dir: cfg.Dir, Patterns: cfg.Patterns, Tags: cfg.Tags, Overlay: cfg.Overlay, Pending: cfg.Pending,
	})
	if ctx.Err() != nil {
		return nil, ctx.Err() // go/packages does not always wrap it
	}
	if err != nil {
		return nil, err
	}
	diags.Sort()
	res := &Result{Diagnostics: fromList(diags)}
	if diags.HasErrors() {
		return res, nil
	}
	byPkg := make(map[*packages.Package][]*analysis.Struct)
	for _, s := range prog.Structs {
		byPkg[s.Package] = append(byPkg[s.Package], s)
	}
	var files []File
	for _, pkg := range prog.Packages {
		dir := packageDir(pkg)
		if dir == "" {
			continue
		}
		path := filepath.Join(dir, Filename)
		structs := byPkg[pkg]
		if len(structs) == 0 {
			if src, err := os.ReadFile(path); err == nil && analysis.IsGenerated(src) {
				files = append(files, File{Path: path})
			}
			continue
		}
		src, err := codegen.Generate(pkg, structs)
		if err != nil {
			var l diag.List
			d := l.Report(diag.Internal, token.Position{Filename: path}, "%v", err)
			d.Details = []string{"this is a bug in tagman; please report it with the code that produces it"}
			res.Diagnostics = append(res.Diagnostics, fromList(l)...)
			return res, nil
		}
		files = append(files, File{Path: path, Source: src, Types: len(structs)})
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	if !cfg.NoVerify {
		vdiags, err := verify(ctx, cfg.Dir, prog, files, cfg.Pending)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		if vdiags.HasErrors() {
			vdiags.Sort()
			res.Diagnostics = append(res.Diagnostics, fromList(vdiags)...)
			return res, nil
		}
	}
	res.Files = files
	res.Program = describe(prog.Structs)
	return res, nil
}

// verify type-checks the packages with their new tagman_gen.go, as the build
// will see them. An error in a generated file is a bug of tagman; one about
// Validate in the user's code is a wrong use of it, which loading tolerated
// while the methods did not exist yet, unless it is about an identifier that
// pending accepts, as when loading. Other errors are left to the build: they
// may name code that another generator writes later.
func verify(ctx context.Context, dir string, prog *analysis.Program, files []File, pending func(name string) bool) (diag.List, error) {
	// The overlay of the run, with the files of tagman blanked: those of
	// packages that no longer get one stay so.
	overlay := maps.Clone(prog.Overlay)
	if overlay == nil {
		overlay = make(map[string][]byte)
	}
	generated := make(map[string]bool)
	for _, f := range files {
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
	}
	pkgs, err := packages.Load(&packages.Config{
		Context:    ctx,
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
			case analysis.IsPending(e, pending):
				// "undefined: NewValidator", of a later generator.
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
