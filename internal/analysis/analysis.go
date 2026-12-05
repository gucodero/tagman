// Package analysis loads the packages that tagman generates code for: it
// finds the rules (functions with //tagman:rule) and the struct types with
// validate tags, and decides how each field is validated.
package analysis

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/gucodero/tagman/internal/diag"
)

const (
	// RulesPath is the import path of the rules that tagman includes.
	RulesPath = "github.com/gucodero/tagman/rules"
	// RuntimePath is the import path of the runtime of generated code.
	RuntimePath = "github.com/gucodero/tagman"
	// BuildTag is set while loading, so that the generated files, which
	// require !tagmangen, are left out.
	BuildTag = "tagmangen"

	tagKey          = "validate"
	directivePrefix = "//tagman:rule"
)

// Config says what to load.
type Config struct {
	Dir      string
	Patterns []string
	Tags     []string
}

// Program is what tagman generates code for.
type Program struct {
	// Packages are the packages that match the patterns.
	Packages []*packages.Package
	// Structs are the struct types that get a Validate method, sorted by
	// package and name.
	Structs []*Struct
}

// Rule is a function with //tagman:rule.
type Rule struct {
	Name    string
	Func    *types.Func
	Pos     token.Position
	Builtin bool
}

// Struct is a struct type that gets a Validate method.
type Struct struct {
	Package *packages.Package
	Type    *types.TypeName
	Fields  []*Field
	// HasValidate is set when the type has a method validate, which
	// Validate calls after the fields.
	HasValidate bool
}

// Field is a field to validate.
type Field struct {
	// Name is the name of the field in Go, and Path its name in paths:
	// its JSON name, or "" for an embedded struct, whose fields are paths
	// of the outer value as in JSON.
	Name string
	Path string
	// Check validates the value of the field.
	Check *Check
}

// Check validates a value of type Type: its rules in order, stopping at the
// first that fails, and then its elements or, for a struct with Validate,
// the struct.
type Check struct {
	Type types.Type
	// OmitEmpty skips everything when the value is the zero value; Zero is
	// the kind of comparison that finds it.
	OmitEmpty bool
	Zero      ZeroKind
	Calls     []*Call
	// Elems validates each element of a slice, array or map: the levels
	// after dive, or nested structs.
	Elems *Check
	// Validate is set when the value has a method Validate to call; on a
	// pointer, when it is not nil.
	Validate bool
}

// empty reports whether the check does nothing.
func (c *Check) empty() bool {
	return c == nil || len(c.Calls) == 0 && c.Elems == nil && !c.Validate
}

// ZeroKind says how generated code compares a value with its zero value.
type ZeroKind uint8

const (
	ZeroString ZeroKind = iota + 1 // == ""
	ZeroNumber                     // == 0
	ZeroBool                       // !v
	ZeroNil                        // == nil
	ZeroLen                        // len(v) == 0
)

// Call is a call of a rule function.
type Call struct {
	Rule *Rule
	// Name and Params are the rule and its arguments as written in the tag.
	Name   string
	Params []string
	// Args are the arguments as Go literals.
	Args []string
	// Deref is set when the rule applies to the value a pointer points
	// to: the call is skipped when the pointer is nil.
	Deref bool
}

// Load loads the packages of cfg and analyzes them. Problems in the user's
// code are diagnostics; the error is for failures of the go command.
func Load(cfg Config) (*Program, diag.List, error) {
	patterns := cfg.Patterns
	if len(patterns) == 0 {
		patterns = []string{"."}
	}
	pcfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports,
		Dir:        cfg.Dir,
		BuildFlags: []string{"-tags=" + strings.Join(append([]string{BuildTag}, cfg.Tags...), ",")},
	}
	user, err := packages.Load(pcfg, patterns...)
	if err != nil {
		return nil, nil, fmt.Errorf("tagman: loading packages: %w", err)
	}
	var diags diag.List
	if len(user) == 0 {
		diags.Report(diag.NoPackages, token.Position{}, "no packages matched %s", strings.Join(patterns, " "))
		return nil, diags, nil
	}
	builtin, err := packages.Load(pcfg, RulesPath)
	if err != nil || len(builtin) != 1 || len(builtin[0].Errors) > 0 {
		d := diags.Report(diag.NoRules, token.Position{}, "cannot load %s, the rules that tagman includes", RulesPath)
		d.Details = []string{"add tagman to the module: go get github.com/gucodero/tagman"}
		return nil, diags, nil
	}
	collectLoadErrors(user, &diags)
	if diags.HasErrors() {
		return nil, diags, nil
	}

	a := &analyzer{rules: make(map[string][]*Rule), diags: &diags}
	a.collectRules(builtin[0], true)
	for _, pkg := range user {
		if pkg.PkgPath != RulesPath {
			a.collectRules(pkg, false)
		}
	}
	a.collectStructs(user)
	if diags.HasErrors() {
		return nil, diags, nil
	}
	prog := &Program{Packages: user}
	for _, s := range a.structs {
		if a.generated[s.tn] {
			prog.Structs = append(prog.Structs, a.analyzeStruct(s))
		}
	}
	sort.SliceStable(prog.Structs, func(i, j int) bool {
		a, b := prog.Structs[i], prog.Structs[j]
		if a.Package.PkgPath != b.Package.PkgPath {
			return a.Package.PkgPath < b.Package.PkgPath
		}
		return a.Type.Name() < b.Type.Name()
	})
	return prog, diags, nil
}

type analyzer struct {
	rules   map[string][]*Rule
	structs []*candidate
	// generated holds the struct types that get a Validate method, and
	// byType the candidates by type.
	generated map[*types.TypeName]bool
	byType    map[*types.TypeName]*candidate
	diags     *diag.List
	// loaded holds the paths of the packages that tagman analyzes.
	loaded map[string]bool
	// cur is the package of the struct being analyzed, whose generated code
	// can call its unexported rules.
	cur *types.Package
}

var ruleNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// collectRules adds the functions of pkg with //tagman:rule, and reports the
// directives that are malformed or not on a function.
func (a *analyzer) collectRules(pkg *packages.Package, builtin bool) {
	for _, file := range pkg.Syntax {
		attached := make(map[*ast.Comment]bool)
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Doc == nil {
				continue
			}
			for _, c := range fd.Doc.List {
				if !isDirective(c.Text) {
					continue
				}
				attached[c] = true
				pos := pkg.Fset.Position(c.Pos())
				fields := strings.Fields(strings.TrimPrefix(c.Text, directivePrefix))
				fn, _ := pkg.TypesInfo.Defs[fd.Name].(*types.Func)
				switch {
				case len(fields) != 1 || !ruleNameRE.MatchString(fields[0]) || fields[0] == kwOmitEmpty || fields[0] == kwDive:
					a.diags.Report(diag.BadDirective, pos, "%s takes the name of the rule: lower case letters, digits and _, starting with a letter, other than omitempty and dive", directivePrefix)
				case fd.Recv != nil:
					a.diags.Report(diag.BadDirective, pos, "%s is not allowed on methods (%s); a rule is a function", directivePrefix, fd.Name.Name)
				case fn != nil && a.checkRule(pkg, fn, fields[0]):
					r := &Rule{Name: fields[0], Func: fn, Pos: pkg.Fset.Position(fn.Pos()), Builtin: builtin}
					a.addRule(r)
				}
			}
		}
		for _, group := range file.Comments {
			for _, c := range group.List {
				if isDirective(c.Text) && !attached[c] {
					a.diags.Report(diag.BadDirective, pkg.Fset.Position(c.Pos()), "%s must be in the doc comment of a function, right above it", directivePrefix)
				}
			}
		}
	}
}

func isDirective(text string) bool {
	rest, ok := strings.CutPrefix(text, directivePrefix)
	return ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t')
}

// checkRule reports a rule function whose signature tagman cannot call: it
// takes the value and the arguments of the tag, of basic types, and returns
// an error.
func (a *analyzer) checkRule(pkg *packages.Package, fn *types.Func, name string) bool {
	sig := fn.Type().(*types.Signature)
	pos := pkg.Fset.Position(fn.Pos())
	res := sig.Results()
	switch {
	case sig.Params().Len() == 0:
		a.diags.Report(diag.BadRule, pos, "rule %s (%s) takes no parameters; its first parameter is the value of the field", name, fn.Name())
		return false
	case res.Len() != 1 || !isError(res.At(0).Type()):
		a.diags.Report(diag.BadRule, pos, "rule %s (%s) must return error: nil when the value passes", name, fn.Name())
		return false
	}
	for i := 1; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		t := v.Type()
		if sig.Variadic() && i == sig.Params().Len()-1 {
			t = t.(*types.Slice).Elem()
		}
		if _, isParam := t.(*types.TypeParam); isParam {
			continue // checked against the type of each field
		}
		if !basic(t) {
			a.diags.Report(diag.BadRule, pkg.Fset.Position(v.Pos()), "parameter %d (%s) of rule %s (%s) has type %s; the arguments of a tag are strings, numbers or booleans",
				i+1, v.Name(), name, fn.Name(), types.TypeString(t, types.RelativeTo(pkg.Types)))
			return false
		}
	}
	return true
}

// addRule adds r to the functions of its rule. A rule of the user cannot take
// the name of a rule that tagman includes.
func (a *analyzer) addRule(r *Rule) {
	if !r.Builtin {
		if fns := a.rules[r.Name]; len(fns) > 0 && fns[0].Builtin {
			a.diags.Report(diag.RuleRedeclared, r.Pos, "rule %s is included in tagman; give yours another name", r.Name)
			return
		}
	}
	a.rules[r.Name] = append(a.rules[r.Name], r)
}

func isError(t types.Type) bool { return types.Identical(t, types.Universe.Lookup("error").Type()) }

// basic reports whether a tag argument can be written for type t.
func basic(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsString|types.IsBoolean|types.IsInteger|types.IsFloat) != 0 && b.Info()&types.IsUntyped == 0
}

// candidate is a struct type of a scanned package, before deciding whether
// it gets a Validate method.
type candidate struct {
	pkg    *packages.Package
	tn     *types.TypeName
	st     *types.Struct
	tags   []string // the validate tag of each field
	tagged []bool   // whether the field has a validate tag, maybe empty
	// has says whether the type has tags, a method validate, or a method
	// Validate of its own.
	hasTags, hasValidate, ownValidate bool
}

// collectStructs finds the struct types of pkgs and decides which get a
// Validate method: those with tags or a method validate, and those that hold
// a value to validate.
func (a *analyzer) collectStructs(pkgs []*packages.Package) {
	a.generated = make(map[*types.TypeName]bool)
	a.byType = make(map[*types.TypeName]*candidate)
	a.loaded = make(map[string]bool)
	for _, pkg := range pkgs {
		a.loaded[pkg.PkgPath] = true
	}
	for _, pkg := range pkgs {
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok {
				continue
			}
			st, ok := named.Underlying().(*types.Struct)
			if !ok {
				continue
			}
			c := &candidate{pkg: pkg, tn: tn, st: st, tags: make([]string, st.NumFields()), tagged: make([]bool, st.NumFields())}
			for i := range st.NumFields() {
				c.tags[i], c.tagged[i] = reflect.StructTag(st.Tag(i)).Lookup(tagKey)
				c.hasTags = c.hasTags || c.tagged[i] && c.tags[i] != kwSkip
			}
			c.ownValidate = hasMethod(named, "Validate")
			if m := method(named, "validate"); m != nil {
				c.hasValidate = a.checkValidateMethod(pkg, tn, m)
			}
			if named.TypeParams().Len() > 0 {
				if c.hasTags || c.hasValidate {
					a.diags.Report(diag.GenericStruct, pkg.Fset.Position(tn.Pos()), "%s is generic; tagman generates Validate for non-generic struct types only", tn.Name())
				}
				continue
			}
			if c.ownValidate && (c.hasTags || c.hasValidate) {
				d := a.diags.Report(diag.ValidateDeclared, pkg.Fset.Position(tn.Pos()), "%s declares Validate, which tagman generates from its validate tags", tn.Name())
				d.Details = []string{"remove Validate and check rules between fields in a method validate() error, which the generated Validate calls"}
				continue
			}
			a.structs = append(a.structs, c)
			a.byType[tn] = c
			if c.hasTags || c.hasValidate {
				a.generated[tn] = true
			}
		}
	}
	// A struct that holds a value to validate gets Validate too.
	for changed := true; changed; {
		changed = false
		for _, c := range a.structs {
			if a.generated[c.tn] || c.ownValidate {
				continue
			}
			for i := range c.st.NumFields() {
				if c.tags[i] != kwSkip && a.holdsValidatable(c.st.Field(i).Type(), 0) {
					a.generated[c.tn], changed = true, true
					break
				}
			}
		}
	}
}

// checkValidateMethod reports a method validate whose signature the
// generated Validate cannot call.
func (a *analyzer) checkValidateMethod(pkg *packages.Package, tn *types.TypeName, m *types.Func) bool {
	sig := m.Type().(*types.Signature)
	if sig.Params().Len() == 0 && sig.Results().Len() == 1 && isError(sig.Results().At(0).Type()) {
		return true
	}
	a.diags.Report(diag.BadValidate, pkg.Fset.Position(m.Pos()), "method validate of %s must be validate() error: the generated Validate calls it after the fields", tn.Name())
	return false
}

// validatable reports whether a value of type t has a method Validate() error
// to call, or will have one generated.
func (a *analyzer) validatable(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	if a.generated[named.Obj()] || a.generatedElsewhere(named) {
		return true
	}
	m := method(named, "Validate")
	if m == nil {
		return false
	}
	sig := m.Type().(*types.Signature)
	return sig.Params().Len() == 0 && sig.Results().Len() == 1 && isError(sig.Results().At(0).Type())
}

// generatedElsewhere reports whether named is a struct type of a package
// that this run does not analyze, which tagman gives a Validate method: it
// has validate tags or a method validate. Its tagman_gen.go is left out while
// loading, so the method is not visible.
func (a *analyzer) generatedElsewhere(named *types.Named) bool {
	pkg := named.Obj().Pkg()
	st, ok := named.Underlying().(*types.Struct)
	if pkg == nil || a.loaded[pkg.Path()] || !ok || named.TypeParams().Len() > 0 {
		return false
	}
	if method(named, "validate") != nil {
		return true
	}
	for i := range st.NumFields() {
		if tag, ok := reflect.StructTag(st.Tag(i)).Lookup(tagKey); ok && tag != kwSkip {
			return true
		}
	}
	return false
}

// holdsValidatable reports whether a value of type t is, points to or holds
// (in a slice, array or map) a value to validate.
func (a *analyzer) holdsValidatable(t types.Type, depth int) bool {
	if depth > 8 {
		return false
	}
	if a.validatable(t) {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return a.validatable(u.Elem())
	case *types.Slice:
		return a.holdsValidatable(u.Elem(), depth+1)
	case *types.Array:
		return a.holdsValidatable(u.Elem(), depth+1)
	case *types.Map:
		return a.holdsValidatable(u.Elem(), depth+1)
	}
	return false
}

// method returns the method named name of *named, declared or promoted.
func method(named *types.Named, name string) *types.Func {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, named.Obj().Pkg(), name)
	m, _ := obj.(*types.Func)
	return m
}

// hasMethod reports whether named declares the method name itself.
func hasMethod(named *types.Named, name string) bool {
	for m := range named.Methods() {
		if m.Name() == name {
			return true
		}
	}
	return false
}

// analyzeStruct decides how each field of c is validated.
func (a *analyzer) analyzeStruct(c *candidate) *Struct {
	s := &Struct{Package: c.pkg, Type: c.tn, HasValidate: c.hasValidate}
	a.cur = c.pkg.Types
	pos := func(i int) token.Position { return c.pkg.Fset.Position(c.st.Field(i).Pos()) }
	for i := range c.st.NumFields() {
		f := c.st.Field(i)
		tag := c.tags[i]
		if tag == kwSkip || f.Name() == "_" {
			continue
		}
		var levels []level
		if c.tagged[i] {
			var err error
			if levels, err = parseTag(tag); err != nil {
				a.diags.Report(diag.BadTag, pos(i), "field %s of %s: invalid tag validate:%q: %v", f.Name(), c.tn.Name(), tag, err)
				continue
			}
		}
		what := fmt.Sprintf("field %s of %s", f.Name(), c.tn.Name())
		check := a.check(f.Type(), levels, what, pos(i))
		if check.empty() {
			continue
		}
		s.Fields = append(s.Fields, &Field{Name: f.Name(), Path: jsonName(f, reflectTag(c.st.Tag(i), "json")), Check: check})
	}
	return s
}

// check builds the check of a value of type t from the levels of its tag.
func (a *analyzer) check(t types.Type, levels []level, what string, pos token.Position) *Check {
	c := &Check{Type: t}
	var lv level
	if len(levels) > 0 {
		lv = levels[0]
	}
	if lv.omitEmpty {
		c.OmitEmpty = true
		if c.Zero = zeroKind(t); c.Zero == 0 {
			a.diags.Report(diag.BadTag, pos, "%s: omitempty needs a type with an obvious empty value (string, number, bool, pointer, slice, map, interface); %s is not one",
				what, a.typeString(t))
		}
	}
	for _, use := range lv.rules {
		if call := a.resolve(use, t, what, pos); call != nil {
			c.Calls = append(c.Calls, call)
		}
	}
	elem, isContainer := elemType(t)
	switch {
	case len(levels) > 1 && !isContainer:
		a.diags.Report(diag.BadTag, pos, "%s: dive applies the next rules to each element of a slice, array or map; %s is not one", what, a.typeString(t))
	case len(levels) > 1:
		c.Elems = a.check(elem, levels[1:], what+" (each element)", pos)
	case isContainer && a.holdsValidatable(elem, 0):
		c.Elems = a.check(elem, nil, what, pos)
	default:
		c.Validate = a.validatable(t)
		if p, ok := t.Underlying().(*types.Pointer); ok && !c.Validate {
			c.Validate = a.validatable(p.Elem())
		}
	}
	return c
}

// resolve finds the function of the rule use that accepts a value of type t,
// or of the type it points to, and checks its arguments.
func (a *analyzer) resolve(use ruleUse, t types.Type, what string, pos token.Position) *Call {
	fns := a.rules[use.name]
	if len(fns) == 0 {
		d := a.diags.Report(diag.UnknownRule, pos, "%s: unknown rule %s", what, use.name)
		if s := a.suggest(use.name); s != "" {
			d.Details = []string{"did you mean " + s + "?"}
		}
		return nil
	}
	type match struct {
		r   *Rule
		sig *types.Signature
	}
	find := func(t types.Type) []match {
		var out []match
		for _, r := range fns {
			if !r.Func.Exported() && r.Func.Pkg() != a.cur {
				continue // the generated code could not call it
			}
			if sig, ok := accepts(r.Func, t); ok {
				out = append(out, match{r, sig})
			}
		}
		return out
	}
	matches, deref := find(t), false
	if p, ok := t.Underlying().(*types.Pointer); ok && len(matches) == 0 {
		matches, deref = find(p.Elem()), true
	}
	switch len(matches) {
	case 0:
		d := a.diags.Report(diag.TypeMismatch, pos, "%s: rule %s does not accept %s", what, use.name, a.typeString(t))
		for _, r := range fns {
			d.Details = append(d.Details, fmt.Sprintf("%s accepts %s", funcName(r.Func), a.accepted(r.Func)))
		}
		return nil
	case 1:
	default:
		d := a.diags.Report(diag.Ambiguous, pos, "%s: %d functions of rule %s accept %s", what, len(matches), use.name, a.typeString(t))
		for _, m := range matches {
			d.Details = append(d.Details, fmt.Sprintf("%s at %s", funcName(m.r.Func), m.r.Pos))
		}
		return nil
	}
	m := matches[0]
	args, err := literals(m.sig, use.args)
	if err != nil {
		a.diags.Report(diag.BadArgs, pos, "%s: %s: %v", what, use, err)
		return nil
	}
	return &Call{Rule: m.r, Name: use.name, Params: use.args, Args: args, Deref: deref}
}

// typeString writes t as the package being analyzed sees it.
func (a *analyzer) typeString(t types.Type) string {
	return types.TypeString(t, types.RelativeTo(a.cur))
}

// accepted describes the values that rule function fn accepts: the type of
// its first parameter, or the constraint of that type when it is a type
// parameter.
func (a *analyzer) accepted(fn *types.Func) string {
	t := fn.Type().(*types.Signature).Params().At(0).Type()
	if tp, ok := t.(*types.TypeParam); ok {
		return a.typeString(tp.Constraint())
	}
	return a.typeString(t)
}

func funcName(fn *types.Func) string { return fn.Pkg().Name() + "." + fn.Name() }

// suggest returns the known rule closest to name, if one is close.
func (a *analyzer) suggest(name string) string {
	best, bestDist := "", 3
	for _, known := range slices.Sorted(mapsKeys(a.rules)) {
		if d := levenshtein(name, known); d < bestDist {
			best, bestDist = known, d
		}
	}
	return best
}

// jsonName is the name of field f in paths: its name in its json tag, else
// "" for an embedded field (its fields are promoted, as in JSON) and its Go
// name for others.
func jsonName(f *types.Var, tag string) string {
	name, _, _ := strings.Cut(tag, ",")
	switch {
	case name != "" && name != "-":
		return name
	case f.Embedded():
		return ""
	}
	return f.Name()
}

// elemType returns the type of the elements of a slice, array or map.
func elemType(t types.Type) (types.Type, bool) {
	switch u := t.Underlying().(type) {
	case *types.Slice:
		return u.Elem(), true
	case *types.Array:
		return u.Elem(), true
	case *types.Map:
		return u.Elem(), true
	}
	return nil, false
}

// zeroKind returns how to find the zero value of t, or 0 if there is no
// simple comparison.
func zeroKind(t types.Type) ZeroKind {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsString != 0:
			return ZeroString
		case u.Info()&types.IsNumeric != 0:
			return ZeroNumber
		case u.Info()&types.IsBoolean != 0:
			return ZeroBool
		}
	case *types.Pointer, *types.Interface, *types.Chan, *types.Signature:
		return ZeroNil
	case *types.Slice, *types.Map:
		return ZeroLen
	}
	return 0
}
