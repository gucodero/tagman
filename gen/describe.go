package gen

import (
	"go/types"

	"github.com/gucodero/tagman/internal/analysis"
)

// Program describes the Validate methods that a run generates: the rules of
// each field, as a generator of OpenAPI schemas or documentation needs them.
type Program struct {
	Structs []Struct `json:"structs"`
}

// Struct is a struct type that gets a Validate method.
type Struct struct {
	// Package is the import path of its package, and Name its name.
	Package string `json:"package"`
	Name    string `json:"name"`
	// Fields are the fields that Validate checks, in order.
	Fields []Field `json:"fields"`
	// ValidateMethod is set when the type has a method validate, for rules
	// between fields, which Validate calls last.
	ValidateMethod bool `json:"validateMethod,omitempty"`
}

// Field is a field that Validate checks.
type Field struct {
	// Name is its name in Go, and Path its name in error paths: its JSON
	// name, or "" for an embedded struct without one, whose fields are
	// promoted as encoding/json does.
	Name string `json:"name"`
	Path string `json:"path"`
	Check
}

// Check is what Validate checks of a value.
type Check struct {
	// Type is the type of the value, qualified by package path.
	Type string `json:"type"`
	// OmitEmpty skips everything when the value is its zero value.
	OmitEmpty bool `json:"omitempty,omitempty"`
	// Rules run in order, up to the first that fails.
	Rules []Rule `json:"rules,omitempty"`
	// Elems checks each element of a slice, array or map: the rules after
	// dive, or the Validate of the elements.
	Elems *Check `json:"elems,omitempty"`
	// Validate is set when the Validate method of the value is called.
	Validate bool `json:"validate,omitempty"`
}

// Rule is a rule of a validate tag.
type Rule struct {
	// Name and Params are as written in the tag: "min" and ["3"].
	Name   string   `json:"name"`
	Params []string `json:"params,omitempty"`
	// Func is the function that implements it, qualified by package path:
	// "github.com/gucodero/tagman/rules.MinString".
	Func string `json:"func"`
	// Builtin is set for the rules that tagman includes, whose meaning a
	// tool may know; the others are rules of the user.
	Builtin bool `json:"builtin,omitempty"`
	// Deref is set when the rule applies to what a pointer points to.
	Deref bool `json:"deref,omitempty"`
}

func describe(structs []*analysis.Struct) *Program {
	p := &Program{Structs: []Struct{}}
	for _, s := range structs {
		d := Struct{Package: s.Package.PkgPath, Name: s.Type.Name(), Fields: []Field{}, ValidateMethod: s.HasValidate}
		for _, f := range s.Fields {
			d.Fields = append(d.Fields, Field{Name: f.Name, Path: f.Path, Check: *describeCheck(f.Check)})
		}
		p.Structs = append(p.Structs, d)
	}
	return p
}

func describeCheck(c *analysis.Check) *Check {
	if c == nil {
		return nil
	}
	d := &Check{Type: types.TypeString(c.Type, nil), OmitEmpty: c.OmitEmpty, Elems: describeCheck(c.Elems), Validate: c.Validate}
	for _, call := range c.Calls {
		fn := call.Rule.Func
		d.Rules = append(d.Rules, Rule{
			Name: call.Name, Params: call.Params, Func: fn.Pkg().Path() + "." + fn.Name(),
			Builtin: call.Rule.Builtin, Deref: call.Deref,
		})
	}
	return d
}
