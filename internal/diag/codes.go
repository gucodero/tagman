package diag

import (
	"fmt"
	"strings"
)

// Code identifies a kind of diagnostic. A code never changes its meaning and
// is never reused.
type Code string

// The codes, by stage: TM0xx loading, TM1xx rules, TM2xx tags, TM3xx struct
// types, TM9xx bugs in tagman.
const (
	CompileError     Code = "TM001"
	NoPackages       Code = "TM002"
	NoRules          Code = "TM003"
	PendingType      Code = "TM004"
	BadRule          Code = "TM101"
	BadDirective     Code = "TM102"
	RuleRedeclared   Code = "TM103"
	UnknownRule      Code = "TM201"
	TypeMismatch     Code = "TM202"
	Ambiguous        Code = "TM203"
	BadArgs          Code = "TM204"
	BadTag           Code = "TM205"
	Inaccessible     Code = "TM206"
	ValidateDeclared Code = "TM301"
	BadValidate      Code = "TM302"
	GenericStruct    Code = "TM303"
	ValidateField    Code = "TM304"
	Conditional      Code = "TM305"
	Internal         Code = "TM901"
)

// DocURL is the address of the documentation of the codes.
const DocURL = "https://github.com/gucodero/tagman/blob/main/README.md#diagnósticos"

// Info documents a code.
type Info struct {
	Code     Code
	Severity Severity
	// Title says what is wrong, in Spanish like the rest of the
	// documentation.
	Title string
}

var registry = []Info{
	{CompileError, Error, "El código no compila"},
	{NoPackages, Error, "Ningún paquete coincide con los patrones"},
	{NoRules, Error, "No se pudo cargar github.com/gucodero/tagman/rules"},
	{PendingType, Error, "Un tipo que tagman necesita lo declara un generador que corre después"},
	{BadRule, Error, "Una función //tagman:rule tiene una firma inválida"},
	{BadDirective, Error, "Directiva //tagman mal escrita o fuera de lugar"},
	{RuleRedeclared, Error, "Una regla propia usa el nombre de una regla incluida"},
	{UnknownRule, Error, "Regla desconocida en un tag"},
	{TypeMismatch, Error, "Ninguna función de la regla acepta el tipo del campo"},
	{Ambiguous, Error, "Varias funciones de la regla aceptan el tipo del campo"},
	{BadArgs, Error, "Los argumentos del tag no encajan con la regla"},
	{BadTag, Error, "Tag validate mal escrito"},
	{Inaccessible, Error, "El código generado no puede llamar a la regla desde el paquete del struct"},
	{ValidateDeclared, Error, "El struct ya declara Validate"},
	{BadValidate, Error, "El método validate tiene una firma inválida"},
	{GenericStruct, Error, "Struct genérico con tags validate"},
	{ValidateField, Error, "El struct tiene un campo llamado Validate"},
	{Conditional, Error, "Struct con tags en un archivo con build constraints"},
	{Internal, Error, "Error interno de tagman"},
}

// Explain returns the documentation of code.
func Explain(code Code) (Info, bool) {
	for _, i := range registry {
		if i.Code == code {
			return i, true
		}
	}
	return Info{}, false
}

// Codes returns every code, in order.
func Codes() []Info { return registry }

func (s Severity) String() string {
	if s == Warning {
		return "warning"
	}
	return "error"
}

// Table renders the codes as a Markdown table, for the README.
func Table() string {
	var b strings.Builder
	b.WriteString("| Código | Qué pasa |\n|---|---|\n")
	for _, i := range registry {
		fmt.Fprintf(&b, "| %s | %s |\n", i.Code, i.Title)
	}
	return b.String()
}
