package gen

import (
	"go/token"

	"github.com/gucodero/tagman/internal/diag"
)

// Diagnostic is a problem in the code, with a stable code such as TM201. Its
// JSON form is the one of newman's diagnostics, so that a tool that runs
// both reads them alike.
type Diagnostic struct {
	// File is an absolute path; File, Line and Column are empty when the
	// problem has no position.
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Column   int      `json:"column,omitempty"`
	Severity string   `json:"severity"` // "error" or "warning"
	Code     string   `json:"code"`
	Message  string   `json:"message"`
	Details  []string `json:"details,omitempty"`
	// Doc is the address of the documentation of Code.
	Doc string `json:"doc"`
}

// IsError reports whether d stops generation.
func (d Diagnostic) IsError() bool { return d.Severity == "error" }

// String formats d as the Go compiler does, with the code at the end of the
// first line:
//
//	/path/to/file.go:12:6: tagman: field Age of SignUp: rule email does not accept int (TM202)
//		rules.Email accepts ~string
func (d Diagnostic) String() string { return toList(Diagnostics{d}).Format("") }

// Diagnostics are the diagnostics of a run.
type Diagnostics []Diagnostic

// HasErrors reports whether one of ds stops generation.
func (ds Diagnostics) HasErrors() bool {
	for _, d := range ds {
		if d.IsError() {
			return true
		}
	}
	return false
}

// Format formats ds one after another, as String does, with the paths under
// dir relative to it.
func (ds Diagnostics) Format(dir string) string { return toList(ds).Format(dir) }

func fromList(l diag.List) Diagnostics {
	out := make(Diagnostics, len(l))
	for i, d := range l {
		sev := "error"
		if d.Severity == diag.Warning {
			sev = "warning"
		}
		out[i] = Diagnostic{
			File: d.Pos.Filename, Line: d.Pos.Line, Column: d.Pos.Column,
			Severity: sev, Code: string(d.Code), Message: d.Message, Details: d.Details, Doc: diag.DocURL,
		}
	}
	return out
}

func toList(ds Diagnostics) diag.List {
	out := make(diag.List, len(ds))
	for i, d := range ds {
		sev := diag.Error
		if !d.IsError() {
			sev = diag.Warning
		}
		out[i] = diag.Diagnostic{
			Pos:      token.Position{Filename: d.File, Line: d.Line, Column: d.Column},
			Severity: sev, Code: diag.Code(d.Code), Message: d.Message, Details: d.Details,
		}
	}
	return out
}
