// Package tagman is the runtime of the code that tagman generates: the
// errors that Validate methods return.
//
// tagman generates, for each struct type with validate tags, a method
//
//	func (v T) Validate() error
//
// that runs the rules of its tags, validates the structs it holds, calls the
// method validate of T if it has one, and returns nil or an Errors with one
// FieldError per field that failed. See the README of the repository for the
// tags and the rules.
package tagman

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// FieldError is a rule that a field did not pass.
type FieldError struct {
	// Path names the field from the validated value, as JSON does: its
	// String is "email", "address.city" or "items[2].sku". It is empty for an
	// error of the whole value, from its validate method.
	Path Path
	// Rule is the name of the rule, such as "min", and Params its arguments
	// in the tag, such as ["3"]. Rule is empty for an error of a validate
	// method.
	Rule   string
	Params []string
	// Err is the error of the rule.
	Err error
}

func (e *FieldError) Error() string {
	if len(e.Path) == 0 {
		return e.Err.Error()
	}
	return e.Path.String() + ": " + e.Err.Error()
}

func (e *FieldError) Unwrap() error { return e.Err }

// MarshalJSON writes e as an object with its path as text and as a JSON
// Pointer, its rule and arguments, and the message of its error:
//
//	{"path":"items[2].sku","pointer":"/items/2/sku","rule":"required","message":"is required"}
func (e *FieldError) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Path    string   `json:"path"`
		Pointer string   `json:"pointer"`
		Rule    string   `json:"rule,omitempty"`
		Params  []string `json:"params,omitempty"`
		Message string   `json:"message"`
	}{e.Path.String(), e.Path.Pointer(), e.Rule, e.Params, e.Err.Error()})
}

// Errorf returns a FieldError for the field at path, for the validate method
// of a struct, which checks rules that involve several fields:
//
//	func (b Booking) validate() error {
//		if !b.End.After(b.Start) {
//			return tagman.Errorf("end", "must be after start")
//		}
//		return nil
//	}
//
// path is written as Path.String writes it: "end", "items[2].sku". To
// report several fields, return an Errors.
func Errorf(path, format string, args ...any) *FieldError {
	return &FieldError{Path: ParsePath(path), Err: fmt.Errorf(format, args...)}
}

// Errors are the fields of a value that did not pass validation, in the
// order of the fields. A Validate method never returns an empty Errors: it
// returns nil. As JSON it is an array of FieldError objects.
type Errors []*FieldError

func (e Errors) Error() string {
	msgs := make([]string, len(e))
	for i, fe := range e {
		msgs[i] = fe.Error()
	}
	return strings.Join(msgs, "; ")
}

// Unwrap returns the error of each field, for errors.Is and errors.As.
func (e Errors) Unwrap() []error {
	out := make([]error, len(e))
	for i, fe := range e {
		out[i] = fe
	}
	return out
}

// Err returns e, or nil if it is empty.
func (e Errors) Err() error {
	if len(e) == 0 {
		return nil
	}
	return e
}

// The methods below are for generated code, which builds paths only when a
// field fails.

// Add records that the field at path did not pass rule.
func (e *Errors) Add(path Path, rule string, params []string, err error) {
	*e = append(*e, &FieldError{Path: path, Rule: rule, Params: params, Err: err})
}

// Nested records err, returned by the Validate or validate method of the
// value at path, prefixing path to the paths of its fields.
func (e *Errors) Nested(path Path, err error) {
	var list Errors
	var one *FieldError
	switch {
	case errors.As(err, &list):
		// A nil Errors returned as an error, as validate may do when nothing
		// failed, adds nothing.
		for _, fe := range list {
			*e = append(*e, prefixed(path, fe))
		}
	case errors.As(err, &one) && one != nil:
		*e = append(*e, prefixed(path, one))
	default:
		*e = append(*e, &FieldError{Path: path, Err: err})
	}
}

func prefixed(path Path, fe *FieldError) *FieldError {
	if len(path) == 0 {
		return fe
	}
	c := *fe
	c.Path = path.Join(fe.Path)
	return &c
}
