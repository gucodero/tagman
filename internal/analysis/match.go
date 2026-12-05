package analysis

import (
	"go/types"
)

// accepts reports whether fn, a rule function, can be called with a value
// of type t as its first argument, and returns its signature for that call:
// instantiated when fn is generic. Type arguments are inferred from t, and
// then from the core types of the constraints (S ~[]E gives E), like the Go
// compiler does for these calls.
func accepts(fn *types.Func, t types.Type) (*types.Signature, bool) {
	sig := fn.Type().(*types.Signature)
	first := sig.Params().At(0).Type()
	tparams := sig.TypeParams()
	if tparams.Len() == 0 {
		return sig, types.AssignableTo(t, first)
	}
	bound := make(map[*types.TypeParam]types.Type)
	if !unify(first, t, bound) {
		return nil, false
	}
	// Infer from the core types of the constraints until nothing changes.
	for changed := true; changed; {
		changed = false
		for tp := range tparams.TypeParams() {
			arg, ok := bound[tp]
			if !ok {
				continue
			}
			core := coreTerm(tp)
			if core == nil {
				continue
			}
			before := len(bound)
			if !unify(core, arg.Underlying(), bound) {
				return nil, false
			}
			changed = changed || len(bound) != before
		}
	}
	targs := make([]types.Type, tparams.Len())
	for i := range targs {
		arg, ok := bound[tparams.At(i)]
		if !ok {
			return nil, false // not inferable from the value
		}
		targs[i] = arg
	}
	inst, err := types.Instantiate(nil, sig, targs, true)
	if err != nil {
		return nil, false // a constraint is not satisfied
	}
	isig := inst.(*types.Signature)
	return isig, types.AssignableTo(t, isig.Params().At(0).Type())
}

// uninferable returns a type parameter of sig that the value of a field does
// not determine: one that the first parameter does not mention, directly or
// through the core types of constraints (E in S ~[]E). accepts cannot call
// such a rule.
func uninferable(sig *types.Signature) *types.TypeParam {
	tparams := sig.TypeParams()
	known := make(map[*types.TypeParam]bool)
	mark := func(t types.Type) {
		for tp := range tparams.TypeParams() {
			if mentions(t, tp) {
				known[tp] = true
			}
		}
	}
	mark(sig.Params().At(0).Type())
	for changed := true; changed; {
		changed = false
		for tp := range tparams.TypeParams() {
			if core := coreTerm(tp); known[tp] && core != nil {
				before := len(known)
				mark(core)
				changed = changed || len(known) != before
			}
		}
	}
	for tp := range tparams.TypeParams() {
		if !known[tp] {
			return tp
		}
	}
	return nil
}

// mentions reports whether t refers to the type parameter tp.
func mentions(t types.Type, tp *types.TypeParam) bool {
	switch t := t.(type) {
	case *types.TypeParam:
		return t == tp
	case *types.Pointer:
		return mentions(t.Elem(), tp)
	case *types.Slice:
		return mentions(t.Elem(), tp)
	case *types.Array:
		return mentions(t.Elem(), tp)
	case *types.Map:
		return mentions(t.Key(), tp) || mentions(t.Elem(), tp)
	case *types.Chan:
		return mentions(t.Elem(), tp)
	case *types.Named:
		for a := range t.TypeArgs().Types() {
			if mentions(a, tp) {
				return true
			}
		}
	}
	return false
}

// unify matches p, a type that may mention type parameters, with t, and
// records the type parameters it binds. A type literal in p matches the
// underlying type of t, as in inference.
func unify(p, t types.Type, bound map[*types.TypeParam]types.Type) bool {
	if tp, ok := p.(*types.TypeParam); ok {
		if prev, ok := bound[tp]; ok {
			return types.Identical(prev, t)
		}
		bound[tp] = t
		return true
	}
	if !mentionsTypeParams(p) {
		return true // checked by assignability once instantiated
	}
	u := t.Underlying()
	switch p := p.(type) {
	case *types.Pointer:
		q, ok := u.(*types.Pointer)
		return ok && unify(p.Elem(), q.Elem(), bound)
	case *types.Slice:
		q, ok := u.(*types.Slice)
		return ok && unify(p.Elem(), q.Elem(), bound)
	case *types.Array:
		q, ok := u.(*types.Array)
		return ok && p.Len() == q.Len() && unify(p.Elem(), q.Elem(), bound)
	case *types.Map:
		q, ok := u.(*types.Map)
		return ok && unify(p.Key(), q.Key(), bound) && unify(p.Elem(), q.Elem(), bound)
	case *types.Chan:
		q, ok := u.(*types.Chan)
		return ok && unify(p.Elem(), q.Elem(), bound)
	}
	return false // a generic named type or a function: not supported
}

// coreTerm returns the single type term of the constraint of tp, such as
// []E for S ~[]E, or nil.
func coreTerm(tp *types.TypeParam) types.Type {
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || iface.NumEmbeddeds() != 1 {
		return nil
	}
	switch e := iface.EmbeddedType(0).(type) {
	case *types.Union:
		if e.Len() == 1 && mentionsTypeParams(e.Term(0).Type()) {
			return e.Term(0).Type()
		}
	default:
		if mentionsTypeParams(e) {
			return e
		}
	}
	return nil
}

// mentionsTypeParams reports whether t refers to a type parameter.
func mentionsTypeParams(t types.Type) bool {
	switch t := t.(type) {
	case *types.TypeParam:
		return true
	case *types.Pointer:
		return mentionsTypeParams(t.Elem())
	case *types.Slice:
		return mentionsTypeParams(t.Elem())
	case *types.Array:
		return mentionsTypeParams(t.Elem())
	case *types.Map:
		return mentionsTypeParams(t.Key()) || mentionsTypeParams(t.Elem())
	case *types.Chan:
		return mentionsTypeParams(t.Elem())
	case *types.Named:
		for a := range t.TypeArgs().Types() {
			if mentionsTypeParams(a) {
				return true
			}
		}
	}
	return false
}
