package analysis

import (
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// IsPending reports whether e is the error of using an identifier that
// nothing declares yet and pending accepts: one of a file that another
// generator writes after tagman. Only "undefined: name" is such an error:
// the type checker gives an invalid type to the expressions that use the
// identifier and reports nothing else about them. What it derives from an
// invalid type elsewhere, like the members that a struct does not get from
// an embedded one, is an error as any other.
func IsPending(e packages.Error, pending func(name string) bool) bool {
	if pending == nil || e.Kind != packages.TypeError {
		return false
	}
	name, ok := undefinedName(e.Msg)
	return ok && pending(name)
}

// undefinedName returns the identifier of an "undefined: name" error of the
// type checker: newmanStart or, when the code qualifies it, with the name
// of the package in that file, users.NewController.
func undefinedName(msg string) (string, bool) {
	name, ok := strings.CutPrefix(msg, "undefined: ")
	if !ok {
		return "", false
	}
	// "undefined: users.newController (but have NewController)".
	name, _, _ = strings.Cut(name, " (but have ")
	pkg, ident, qualified := strings.Cut(name, ".")
	if !qualified {
		pkg, ident = ident, pkg
	}
	if !token.IsIdentifier(ident) || qualified && !token.IsIdentifier(pkg) {
		return "", false
	}
	return name, true
}

// pendingHelp says, in the details of a diagnostic about a type that is not
// declared, why loading did not report it.
const pendingHelp = "the identifier is declared by a file that another generator writes after tagman runs"

// unknown reports whether t is, or is made of, a type that is not declared:
// with Config.Pending, an identifier of a later generator that the code uses
// as a type leaves an invalid type there. What tagman would decide from such
// a type, like the function of a rule that accepts it, may not hold for the
// real one.
func (a *analyzer) unknown(t types.Type) bool {
	return a.pending && a.unknownType(t, make(map[types.Type]bool))
}

func (a *analyzer) unknownType(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	some := func(n int, at func(int) types.Type) bool {
		for i := range n {
			if a.unknownType(at(i), seen) {
				return true
			}
		}
		return false
	}
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		return t.Kind() == types.Invalid
	case *types.Pointer:
		return a.unknownType(t.Elem(), seen)
	case *types.Slice:
		return a.unknownType(t.Elem(), seen)
	case *types.Array:
		return a.unknownType(t.Elem(), seen)
	case *types.Chan:
		return a.unknownType(t.Elem(), seen)
	case *types.Map:
		return a.unknownType(t.Key(), seen) || a.unknownType(t.Elem(), seen)
	case *types.Tuple:
		return some(t.Len(), func(i int) types.Type { return t.At(i).Type() })
	case *types.Signature:
		return some(t.TypeParams().Len(), func(i int) types.Type { return t.TypeParams().At(i) }) ||
			a.unknownType(t.Params(), seen) || a.unknownType(t.Results(), seen)
	case *types.Struct:
		return some(t.NumFields(), func(i int) types.Type { return t.Field(i).Type() })
	case *types.Interface:
		return some(t.NumEmbeddeds(), t.EmbeddedType) ||
			some(t.NumExplicitMethods(), func(i int) types.Type { return t.ExplicitMethod(i).Type() })
	case *types.Union:
		return some(t.Len(), func(i int) types.Type { return t.Term(i).Type() })
	case *types.TypeParam:
		return a.unknownType(t.Constraint(), seen)
	case *types.Named:
		if some(t.TypeArgs().Len(), func(i int) types.Type { return t.TypeArgs().At(i) }) {
			return true
		}
		// Only the packages that tagman type-checks from source, those of
		// the main module, can use a pending identifier.
		if pkg := t.Obj().Pkg(); pkg == nil || a.deps[pkg.Path()] == nil {
			return false
		}
		// An instance takes its invalid types from its arguments, walked
		// above, or from its declaration: walking the origin once, and not
		// the underlying type of each instance, ends on an instantiation
		// cycle, which the type checker does not report once it has seen an
		// error.
		o := t.Origin()
		if o != t {
			if seen[o] {
				return false
			}
			seen[o] = true
		}
		return a.unknownType(o.Underlying(), seen)
	}
	return false
}
