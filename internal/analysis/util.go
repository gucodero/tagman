package analysis

import (
	"fmt"
	"go/token"
	"go/types"
	"iter"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/gucodero/tagman/internal/diag"
)

func reflectTag(tag, key string) string { return reflect.StructTag(tag).Get(key) }

// plural spells n arguments: "1 argument", "2 arguments".
func plural(n int) string {
	if n == 1 {
		return "1 argument"
	}
	return strconv.Itoa(n) + " arguments"
}

func mapsKeys[K comparable, V any](m map[K]V) iter.Seq[K] { return maps.Keys(m) }

// literals writes the arguments of a tag as Go literals for the parameters
// of sig after the first, which receives the value.
func literals(sig *types.Signature, args []string) ([]string, error) {
	params := sig.Params()
	fixed := params.Len() - 1
	if sig.Variadic() {
		fixed--
	}
	switch {
	case !sig.Variadic() && len(args) != fixed:
		return nil, fmt.Errorf("takes %s, got %d", plural(fixed), len(args))
	case sig.Variadic() && len(args) < fixed:
		return nil, fmt.Errorf("takes at least %s, got %d", plural(fixed), len(args))
	}
	out := make([]string, len(args))
	for i, arg := range args {
		var t types.Type
		if i < fixed {
			t = params.At(i + 1).Type()
		} else {
			t = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		}
		lit, err := literal(t, arg)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %v", i+1, err)
		}
		out[i] = lit
	}
	return out, nil
}

// literal writes arg as a Go constant of type t.
func literal(t types.Type, arg string) (string, error) {
	b, ok := t.Underlying().(*types.Basic)
	if !ok || !basic(t) {
		return "", fmt.Errorf("%q cannot be written for type %s", arg, types.TypeString(t, nil))
	}
	info := b.Info()
	switch {
	case info&types.IsString != 0:
		return strconv.Quote(arg), nil
	case info&types.IsBoolean != 0:
		v, err := strconv.ParseBool(arg)
		if err != nil {
			return "", fmt.Errorf("%q is not a boolean (true or false)", arg)
		}
		return strconv.FormatBool(v), nil
	case info&types.IsUnsigned != 0:
		v, err := strconv.ParseUint(arg, 10, bits(b))
		if err != nil {
			return "", fmt.Errorf("%q is not a valid %s", arg, types.TypeString(t, nil))
		}
		return strconv.FormatUint(v, 10), nil
	case info&types.IsInteger != 0:
		v, err := strconv.ParseInt(arg, 10, bits(b))
		if err != nil {
			return "", fmt.Errorf("%q is not a valid %s", arg, types.TypeString(t, nil))
		}
		return strconv.FormatInt(v, 10), nil
	case info&types.IsFloat != 0:
		size := 64
		if b.Kind() == types.Float32 {
			size = 32
		}
		v, err := strconv.ParseFloat(arg, size)
		if err != nil || strings.ContainsAny(arg, "xXpP_") {
			return "", fmt.Errorf("%q is not a valid %s", arg, types.TypeString(t, nil))
		}
		s := strconv.FormatFloat(v, 'g', -1, size)
		if !strings.ContainsAny(s, ".eEn") { // keep it a float constant
			s += ".0"
		}
		return s, nil
	}
	return "", fmt.Errorf("%q cannot be written for type %s", arg, types.TypeString(t, nil))
}

// bits is the size of an integer kind, for strconv.
func bits(b *types.Basic) int {
	switch b.Kind() {
	case types.Int8, types.Uint8:
		return 8
	case types.Int16, types.Uint16:
		return 16
	case types.Int32, types.Uint32:
		return 32
	}
	return 64
}

// collectLoadErrors reports the errors of loading pkgs, except calls of
// Validate methods that tagman has not generated yet.
func collectLoadErrors(pkgs []*packages.Package, diags *diag.List) {
	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		for _, e := range pkg.Errors {
			if e.Kind == packages.TypeError && strings.Contains(e.Msg, "has no field or method Validate") {
				continue
			}
			if e.Kind == packages.ListError && strings.HasPrefix(e.Msg, "# ") {
				continue // compiler output, repeated as type errors
			}
			diags.Report(diag.CompileError, parsePos(e.Pos), "%s", e.Msg)
		}
	})
}

// parsePos parses a position file:line:col or file:line.
func parsePos(s string) token.Position {
	var pos token.Position
	parts := strings.Split(s, ":")
	if len(parts) >= 3 {
		pos.Column, _ = strconv.Atoi(parts[len(parts)-1])
		pos.Line, _ = strconv.Atoi(parts[len(parts)-2])
		pos.Filename = strings.Join(parts[:len(parts)-2], ":")
	} else if len(parts) == 2 {
		pos.Line, _ = strconv.Atoi(parts[1])
		pos.Filename = parts[0]
	}
	return pos
}

// levenshtein is the edit distance between a and b.
func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
