package analysis

import (
	"fmt"
	"go/build"
	"go/token"
	"go/types"
	"math"
	"math/big"
	"path/filepath"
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
			return "", fmt.Errorf("%q is not a valid %s%s", arg, types.TypeString(t, nil), on32(b, arg))
		}
		return strconv.FormatUint(v, 10), nil
	case info&types.IsInteger != 0:
		v, err := strconv.ParseInt(arg, 10, bits(b))
		if err != nil {
			return "", fmt.Errorf("%q is not a valid %s%s", arg, types.TypeString(t, nil), on32(b, arg))
		}
		return strconv.FormatInt(v, 10), nil
	case info&types.IsFloat != 0:
		size := 64
		if b.Kind() == types.Float32 {
			size = 32
		}
		v, err := strconv.ParseFloat(arg, size)
		if err != nil || strings.ContainsAny(arg, "xXpP_") || math.IsInf(v, 0) || math.IsNaN(v) {
			return "", fmt.Errorf("%q is not a valid %s (a finite number)", arg, types.TypeString(t, nil))
		}
		if exact, _, err := big.ParseFloat(arg, 10, 256, big.ToNearestEven); v == 0 && (err != nil || exact.Sign() != 0) {
			return "", fmt.Errorf("%q is too small for %s: it would be 0", arg, types.TypeString(t, nil))
		}
		s := strconv.FormatFloat(v, 'g', -1, size)
		if !strings.ContainsAny(s, ".eEn") { // keep it a float constant
			s += ".0"
		}
		return s, nil
	}
	return "", fmt.Errorf("%q cannot be written for type %s", arg, types.TypeString(t, nil))
}

// on32 explains why arg, a valid 64-bit integer, is not one of kind b,
// whose size depends on the platform.
func on32(b *types.Basic, arg string) string {
	switch b.Kind() {
	case types.Int:
		if _, err := strconv.ParseInt(arg, 10, 64); err == nil {
			return " on 32-bit platforms; use int64"
		}
	case types.Uint, types.Uintptr:
		if _, err := strconv.ParseUint(arg, 10, 64); err == nil {
			return " on 32-bit platforms; use uint64"
		}
	}
	return ""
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
	case types.Int, types.Uint, types.Uintptr:
		return 32 // the generated file builds for every platform, 32-bit ones too
	}
	return 64
}

// conditional reports whether the file at path builds only on some
// platforms or with some build tags: by its //go:build line or its name.
func conditional(path string) bool {
	dir, name := filepath.Split(path)
	for _, p := range [][2]string{{"linux", "amd64"}, {"windows", "386"}, {"darwin", "arm64"}, {"js", "wasm"}} {
		ctx := build.Default
		ctx.GOOS, ctx.GOARCH, ctx.BuildTags = p[0], p[1], nil
		if ok, err := ctx.MatchFile(dir, name); err == nil && !ok {
			return true
		}
	}
	return false
}

// collectLoadErrors reports the errors of loading pkgs, except calls of
// Validate methods that tagman has not generated yet and, with pending, uses
// of the identifiers that a later generator declares.
func collectLoadErrors(pkgs []*packages.Package, pending func(name string) bool, diags *diag.List) {
	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		for _, e := range pkg.Errors {
			if e.Kind == packages.TypeError && refersToValidate(e.Msg) {
				continue // checked again once generated; see generator.Verify
			}
			if e.Kind == packages.ListError && strings.HasPrefix(e.Msg, "# ") {
				continue // compiler output, repeated as type errors
			}
			if IsPending(e, pending) {
				continue // left to whoever runs the generator that declares it
			}
			diags.Report(diag.CompileError, ParsePos(e.Pos), "%s", e.Msg)
		}
	})
}

// refersToValidate reports whether a type error may come from a Validate
// method that tagman generates: a call, or a type that must implement an
// interface with it.
func refersToValidate(msg string) bool {
	return strings.Contains(msg, "has no field or method Validate") || strings.Contains(msg, "missing method Validate)")
}

// ParsePos parses a position file:line:col or file:line.
func ParsePos(s string) token.Position {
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
