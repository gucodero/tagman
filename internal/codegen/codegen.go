// Package codegen writes tagman_gen.go: a method Validate for each struct
// type of a package that analysis selected.
//
// Validate checks the fields in order. The rules of a field run in the order
// of its tag and stop at the first that fails, as later rules usually assume
// the earlier ones (required before email). Then come the elements of a
// slice, array or map (dive, or values to validate) and the struct of the
// field, if it has a method Validate. The method validate of the type runs
// last. Nothing is allocated unless a field fails.
package codegen

import (
	"bytes"
	"fmt"
	"go/format"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/gucodero/tagman/internal/analysis"
)

// Generate writes the source of tagman_gen.go for pkg, with the methods of
// structs, which are all of pkg.
func Generate(pkg *packages.Package, structs []*analysis.Struct) ([]byte, error) {
	g := &generator{pkg: pkg.Types}
	g.names = newNames(pkg.Types)
	g.imports = newImports(pkg.Types, g.names)
	var body bytes.Buffer
	for _, s := range structs {
		g.writeStruct(&body, s)
	}
	var src bytes.Buffer
	src.WriteString(analysis.Header + "\n\n")
	fmt.Fprintf(&src, "//go:build !%s\n\n", analysis.BuildTag)
	fmt.Fprintf(&src, "package %s\n\n", pkg.Types.Name())
	g.imports.write(&src)
	src.Write(body.Bytes())
	out, err := format.Source(src.Bytes())
	if err != nil {
		return src.Bytes(), fmt.Errorf("tagman: formatting generated code: %w", err)
	}
	return out, nil
}

type generator struct {
	pkg     *types.Package
	imports *imports
	names   names
}

// names are the identifiers that generated methods declare. None is a name
// of the package, which the methods may refer to (a rule, a type).
type names struct {
	recv, errs, err string
	// index, elem and key are the prefixes of the variables of loops,
	// followed by the depth: i0, e0, k0.
	index, elem, key string
}

func newNames(pkg *types.Package) names {
	scope := pkg.Scope()
	pick := func(candidates ...string) string {
		for _, c := range candidates {
			if scope.Lookup(c) == nil {
				return c
			}
		}
		for i := 2; ; i++ {
			if c := candidates[0] + strconv.Itoa(i); scope.Lookup(c) == nil {
				return c
			}
		}
	}
	n := names{recv: pick("v", "value"), errs: pick("errs", "tagmanErrs"), err: pick("err", "tagmanErr")}
	// Loop prefixes that no name of the package followed by digits takes.
	for _, p := range [][3]string{{"i", "e", "k"}, {"idx", "elem", "key"}, {"tagmanI", "tagmanE", "tagmanK"}} {
		clash := false
		for _, name := range scope.Names() {
			for _, prefix := range p {
				if rest, ok := strings.CutPrefix(name, prefix); ok && rest != "" && strings.Trim(rest, "0123456789") == "" {
					clash = true
				}
			}
		}
		if !clash {
			n.index, n.elem, n.key = p[0], p[1], p[2]
			break
		}
	}
	return n
}

// taken reports whether name is an identifier that generated methods
// declare.
func (n names) taken(name string) bool {
	if name == n.recv || name == n.errs || name == n.err {
		return true
	}
	for _, prefix := range []string{n.index, n.elem, n.key} {
		if rest, ok := strings.CutPrefix(name, prefix); ok && rest != "" && strings.Trim(rest, "0123456789") == "" {
			return true
		}
	}
	return false
}

func (g *generator) writeStruct(w *bytes.Buffer, s *analysis.Struct) {
	name, n := s.Type.Name(), g.names
	if s.HasValidate {
		fmt.Fprintf(w, "// Validate checks the validate tags of %s and the values it holds, and\n// then calls validate.", name)
	} else {
		fmt.Fprintf(w, "// Validate checks the validate tags of %s and the values it holds.", name)
	}
	fmt.Fprintf(w, "\n// It returns nil or a %s.Errors with the fields that failed.\n", g.tagman())
	fmt.Fprintf(w, "func (%s %s) Validate() error {\n", n.recv, name)
	fmt.Fprintf(w, "var %s %s.Errors\n", n.errs, g.tagman())
	for _, f := range s.Fields {
		// The rules of an embedded field without a JSON name use its Go
		// name; its fields are promoted, so the errors of its Validate are
		// not prefixed.
		addPath := f.Path
		if addPath == "" {
			addPath = f.Name
		}
		path := []string{g.field(addPath)}
		var nested []string
		if f.Path != "" {
			nested = path
		}
		for _, stmt := range g.check(f.Check, n.recv+"."+f.Name, path, nested, 0) {
			w.WriteString(stmt + "\n")
		}
	}
	if s.HasValidate {
		fmt.Fprintf(w, "if %s := %s.validate(); %s != nil {\n%s.Nested(nil, %s)\n}\n", n.err, n.recv, n.err, n.errs, n.err)
	}
	fmt.Fprintf(w, "return %s.Err()\n}\n\n", n.errs)
}

func (g *generator) tagman() string { return g.imports.name(analysis.RuntimePath, "tagman") }

// field is the expression of the path segment of the field named name.
func (g *generator) field(name string) string {
	return fmt.Sprintf("%s.Field(%s)", g.tagman(), strconv.Quote(name))
}

// path is the expression of a tagman.Path with the segments segs, which the
// generated code builds only when a field fails.
func (g *generator) path(segs []string) string {
	if len(segs) == 0 {
		return "nil"
	}
	return g.tagman() + ".Path{" + strings.Join(segs, ", ") + "}"
}

// with returns segs followed by seg, in a new slice.
func with(segs []string, seg string) []string { return append(slices.Clip(segs), seg) }

// check returns the statements that validate val, a value of c.Type: path is
// the expression of its path for its rules, and nested for the errors of the
// values it holds (they differ for an embedded struct, whose fields are paths
// of the outer value).
func (g *generator) check(c *analysis.Check, val string, path, nested []string, depth int) []string {
	// omitempty on a pointer already checks that it is not nil.
	guarded := c.OmitEmpty && c.Zero == analysis.ZeroNil
	stmts := g.calls(c, val, path, nested, depth, 0, guarded)
	if c.OmitEmpty && len(stmts) > 0 {
		return []string{"if " + nonZero(c.Zero, val) + " {\n" + strings.Join(stmts, "\n") + "\n}"}
	}
	return stmts
}

// calls returns the statements of the calls of c from the i-th on, each in
// the else branch of the previous one, and then those of what c holds.
// guarded is set inside the check that a pointer is not nil.
func (g *generator) calls(c *analysis.Check, val string, path, nested []string, depth, i int, guarded bool) []string {
	if i == len(c.Calls) {
		return g.held(c, val, nested, depth)
	}
	n := g.names
	call := c.Calls[i]
	if call.Deref && !guarded && allDeref(c.Calls[i:]) && !c.Validate && c.Elems == nil {
		// What is left needs the value: skip it all when the pointer is nil.
		rest := g.calls(c, val, path, nested, depth, i, true)
		return []string{"if " + val + " != nil {\n" + strings.Join(rest, "\n") + "\n}"}
	}
	arg := val
	if call.Deref {
		arg = "*" + val
	}
	invoke := fmt.Sprintf("%s(%s)", g.funcRef(call.Rule.Func), strings.Join(append([]string{arg}, call.Args...), ", "))
	params := "nil"
	if len(call.Params) > 0 {
		quoted := make([]string, len(call.Params))
		for j, p := range call.Params {
			quoted[j] = strconv.Quote(p)
		}
		params = "[]string{" + strings.Join(quoted, ", ") + "}"
	}
	add := fmt.Sprintf("{\n%s.Add(%s, %q, %s, %s)\n}", n.errs, g.path(path), call.Name, params, n.err)
	var stmt string
	if call.Deref && !guarded {
		// A nil pointer passes this rule, and the next ones still run.
		stmt = fmt.Sprintf("{\nvar %s error\nif %s != nil {\n%s = %s\n}\nif %s != nil %s", n.err, val, n.err, invoke, n.err, add)
	} else {
		stmt = fmt.Sprintf("if %s := %s; %s != nil %s", n.err, invoke, n.err, add)
	}
	rest := g.calls(c, val, path, nested, depth, i+1, guarded)
	switch {
	case len(rest) == 0:
	case len(rest) == 1 && (strings.HasPrefix(rest[0], "if ") || strings.HasPrefix(rest[0], "{")):
		stmt += " else " + rest[0]
	default:
		stmt += " else {\n" + strings.Join(rest, "\n") + "\n}"
	}
	if call.Deref && !guarded {
		stmt += "\n}"
	}
	return []string{stmt}
}

// allDeref reports whether every call applies to what a pointer points to.
func allDeref(calls []*analysis.Call) bool {
	for _, c := range calls {
		if !c.Deref {
			return false
		}
	}
	return true
}

// held returns the statements that validate what val holds: its elements,
// and then the value itself through its method Validate.
func (g *generator) held(c *analysis.Check, val string, nested []string, depth int) []string {
	n := g.names
	var out []string
	if c.Elems != nil {
		i, e := fmt.Sprintf("%s%d", n.index, depth), fmt.Sprintf("%s%d", n.elem, depth)
		elemPath := with(nested, fmt.Sprintf("%s.Index(%s)", g.tagman(), i))
		container := c.Type
		if p, ok := container.Underlying().(*types.Pointer); ok {
			container = p.Elem()
		}
		if _, isMap := container.Underlying().(*types.Map); isMap {
			i = fmt.Sprintf("%s%d", n.key, depth)
			elemPath = with(nested, fmt.Sprintf("%s.Key(%s)", g.tagman(), i))
		}
		if body := g.check(c.Elems, e, elemPath, elemPath, depth+1); len(body) > 0 {
			src := val
			if c.ElemsPtr {
				src = "*" + val
			}
			loop := fmt.Sprintf("for %s, %s := range %s {\n%s\n}", i, e, src, strings.Join(body, "\n"))
			if c.ElemsPtr {
				loop = "if " + val + " != nil {\n" + loop + "\n}"
			}
			out = append(out, loop)
		}
	}
	if c.Validate {
		stmt := fmt.Sprintf("if %s := %s.Validate(); %s != nil {\n%s.Nested(%s, %s)\n}", n.err, val, n.err, n.errs, g.path(nested), n.err)
		switch c.Type.Underlying().(type) {
		case *types.Pointer, *types.Interface:
			stmt = "if " + val + " != nil {\n" + stmt + "\n}"
		}
		out = append(out, stmt)
	}
	return out
}

// nonZero is the condition that val is not the zero value.
func nonZero(k analysis.ZeroKind, val string) string {
	switch k {
	case analysis.ZeroString:
		return val + ` != ""`
	case analysis.ZeroNumber:
		return val + " != 0"
	case analysis.ZeroBool:
		return val
	case analysis.ZeroNil:
		return val + " != nil"
	}
	return "len(" + val + ") != 0"
}

func (g *generator) funcRef(fn *types.Func) string {
	if fn.Pkg() == g.pkg {
		return fn.Name()
	}
	return g.imports.name(fn.Pkg().Path(), fn.Pkg().Name()) + "." + fn.Name()
}

// imports gives each imported package a name that nothing in the generated
// file hides.
type imports struct {
	byPath map[string]string
	taken  map[string]bool
	locals names
}

func newImports(pkg *types.Package, locals names) *imports {
	im := &imports{byPath: make(map[string]string), taken: make(map[string]bool), locals: locals}
	for _, n := range pkg.Scope().Names() {
		im.taken[n] = true
	}
	for _, n := range types.Universe.Names() {
		im.taken[n] = true
	}
	return im
}

// name returns the name of the import of path, adding it on first use.
func (im *imports) name(p, pkgName string) string {
	if n, ok := im.byPath[p]; ok {
		return n
	}
	n := pkgName
	for i := 2; im.taken[n] || im.locals.taken(n); i++ {
		n = pkgName + strconv.Itoa(i)
	}
	im.taken[n] = true
	im.byPath[p] = n
	return n
}

func (im *imports) write(w *bytes.Buffer) {
	paths := slices.Sorted(func(yield func(string) bool) {
		for p := range im.byPath {
			if !yield(p) {
				return
			}
		}
	})
	w.WriteString("import (\n")
	for _, p := range paths {
		if n := im.byPath[p]; n == path.Base(p) {
			fmt.Fprintf(w, "%q\n", p)
		} else {
			fmt.Fprintf(w, "%s %q\n", n, p)
		}
	}
	w.WriteString(")\n\n")
}
