// Package rules has the rules that tagman includes. They are written like
// any rule of yours: a function with the directive //tagman:rule <name>,
// whose first parameter is the value of the field and the others the
// arguments of the tag, that returns nil or the error to report.
//
// Several functions can declare the same rule for different types, like
// min for numbers, strings, slices and maps: tagman calls the one whose
// first parameter accepts the type of the field.
package rules

import (
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Integer is a type with an integer kind.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// Float is a type with a floating-point kind.
type Float interface{ ~float32 | ~float64 }

// Number is a type with an integer or floating-point kind.
type Number interface{ Integer | Float }

// Required fails on the zero value: "", 0, false, nil, a zero struct.
//
//tagman:rule required
func Required[T comparable](v T) error {
	var zero T
	if v == zero {
		return errRequired
	}
	return nil
}

// RequiredSlice fails on an empty slice.
//
//tagman:rule required
func RequiredSlice[S ~[]E, E any](v S) error {
	if len(v) == 0 {
		return errRequired
	}
	return nil
}

// RequiredMap fails on an empty map.
//
//tagman:rule required
func RequiredMap[M ~map[K]V, K comparable, V any](v M) error {
	if len(v) == 0 {
		return errRequired
	}
	return nil
}

var errRequired = fmt.Errorf("is required")

// MinNumber: min=3 on a number.
//
//tagman:rule min
func MinNumber[T Number](v, min T) error {
	if v < min {
		return fmt.Errorf("must be at least %v", min)
	}
	return nil
}

// MinString: min=3 on a string counts its characters (runes).
//
//tagman:rule min
func MinString[S ~string](v S, n int) error {
	if utf8.RuneCountInString(string(v)) < n {
		return fmt.Errorf("must have at least %s", count(n, "character"))
	}
	return nil
}

// MinSlice: min=1 on a slice counts its items.
//
//tagman:rule min
func MinSlice[S ~[]E, E any](v S, n int) error {
	if len(v) < n {
		return fmt.Errorf("must have at least %s", count(n, "item"))
	}
	return nil
}

// MinMap: min=1 on a map counts its entries.
//
//tagman:rule min
func MinMap[M ~map[K]V, K comparable, V any](v M, n int) error {
	if len(v) < n {
		return fmt.Errorf("must have at least %s", count(n, "item"))
	}
	return nil
}

// MaxNumber: max=10 on a number.
//
//tagman:rule max
func MaxNumber[T Number](v, max T) error {
	if v > max {
		return fmt.Errorf("must be at most %v", max)
	}
	return nil
}

// MaxString: max=80 on a string counts its characters (runes).
//
//tagman:rule max
func MaxString[S ~string](v S, n int) error {
	if utf8.RuneCountInString(string(v)) > n {
		return fmt.Errorf("must have at most %s", count(n, "character"))
	}
	return nil
}

// MaxSlice: max=10 on a slice counts its items.
//
//tagman:rule max
func MaxSlice[S ~[]E, E any](v S, n int) error {
	if len(v) > n {
		return fmt.Errorf("must have at most %s", count(n, "item"))
	}
	return nil
}

// MaxMap: max=10 on a map counts its entries.
//
//tagman:rule max
func MaxMap[M ~map[K]V, K comparable, V any](v M, n int) error {
	if len(v) > n {
		return fmt.Errorf("must have at most %s", count(n, "item"))
	}
	return nil
}

// LenString: len=8 on a string counts its characters (runes).
//
//tagman:rule len
func LenString[S ~string](v S, n int) error {
	if utf8.RuneCountInString(string(v)) != n {
		return fmt.Errorf("must have exactly %s", count(n, "character"))
	}
	return nil
}

// LenSlice: len=3 on a slice counts its items.
//
//tagman:rule len
func LenSlice[S ~[]E, E any](v S, n int) error {
	if len(v) != n {
		return fmt.Errorf("must have exactly %s", count(n, "item"))
	}
	return nil
}

// LenMap: len=3 on a map counts its entries.
//
//tagman:rule len
func LenMap[M ~map[K]V, K comparable, V any](v M, n int) error {
	if len(v) != n {
		return fmt.Errorf("must have exactly %s", count(n, "item"))
	}
	return nil
}

// Gt: gt=0 on a number.
//
//tagman:rule gt
func Gt[T Number](v, n T) error {
	if v <= n {
		return fmt.Errorf("must be greater than %v", n)
	}
	return nil
}

// Gte: gte=0 on a number.
//
//tagman:rule gte
func Gte[T Number](v, n T) error {
	if v < n {
		return fmt.Errorf("must be greater than or equal to %v", n)
	}
	return nil
}

// Lt: lt=100 on a number.
//
//tagman:rule lt
func Lt[T Number](v, n T) error {
	if v >= n {
		return fmt.Errorf("must be less than %v", n)
	}
	return nil
}

// Lte: lte=100 on a number.
//
//tagman:rule lte
func Lte[T Number](v, n T) error {
	if v > n {
		return fmt.Errorf("must be less than or equal to %v", n)
	}
	return nil
}

// Eq: eq=1 requires that value.
//
//tagman:rule eq
func Eq[T comparable](v, x T) error {
	if v != x {
		return fmt.Errorf("must be %v", x)
	}
	return nil
}

// Ne: ne=0 rejects that value.
//
//tagman:rule ne
func Ne[T comparable](v, x T) error {
	if v == x {
		return fmt.Errorf("must not be %v", x)
	}
	return nil
}

// OneOf: oneof=red green blue. Write a value with spaces in single quotes:
// oneof='dark blue' red.
//
//tagman:rule oneof
func OneOf[T comparable](v T, options ...T) error {
	for _, o := range options {
		if v == o {
			return nil
		}
	}
	parts := make([]string, len(options))
	for i, o := range options {
		parts[i] = fmt.Sprint(o)
	}
	return fmt.Errorf("must be one of: %s", strings.Join(parts, ", "))
}

// Email requires an address such as ana@example.com: a local part of
// letters, digits and !#$%&'*+/=?^_`{|}~- separated by single dots, and a
// domain name with at least two labels of letters, digits and hyphens. It
// rejects display names ("Ana <ana@example.com>") and quoted local parts.
// Bytes beyond ASCII (UTF-8 letters) are accepted in both parts.
//
//tagman:rule email
func Email[S ~string](v S) error {
	s := string(v)
	at := strings.LastIndexByte(s, '@')
	if len(s) > 254 || at < 1 || at > 64 || !emailLocal(s[:at]) || !domain(s[at+1:]) {
		return fmt.Errorf("must be a valid email address")
	}
	return nil
}

// emailLocal reports whether s is a valid local part of an email address.
func emailLocal(s string) bool {
	if s[0] == '.' || s[len(s)-1] == '.' || strings.Contains(s, "..") {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if !(c >= 0x80 || isAlnum(c) || strings.IndexByte(".!#$%&'*+/=?^_`{|}~-", c) >= 0) {
			return false
		}
	}
	return true
}

// domain reports whether s is a domain name with at least two labels.
func domain(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	labels := 0
	for label := range strings.SplitSeq(s, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			if c := label[i]; !(c >= 0x80 || isAlnum(c) || c == '-') {
				return false
			}
		}
		labels++
	}
	return labels >= 2
}

func isAlnum(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// URL requires an absolute URL with a scheme and a host.
//
//tagman:rule url
func URL[S ~string](v S) error {
	u, err := url.ParseRequestURI(string(v))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("must be a valid URL")
	}
	return nil
}

// UUID requires the canonical form, such as
// 123e4567-e89b-12d3-a456-426614174000, in any case.
//
//tagman:rule uuid
func UUID[S ~string](v S) error {
	s := string(v)
	ok := len(s) == 36
	for i := 0; ok && i < len(s); i++ {
		switch i {
		case 8, 13, 18, 23:
			ok = s[i] == '-'
		default:
			c := s[i]
			ok = '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
		}
	}
	if !ok {
		return fmt.Errorf("must be a valid UUID")
	}
	return nil
}

// IP requires an IPv4 or IPv6 address.
//
//tagman:rule ip
func IP[S ~string](v S) error {
	if _, err := netip.ParseAddr(string(v)); err != nil {
		return fmt.Errorf("must be a valid IP address")
	}
	return nil
}

// Alpha requires letters only.
//
//tagman:rule alpha
func Alpha[S ~string](v S) error {
	if !all(string(v), unicode.IsLetter) {
		return fmt.Errorf("must contain only letters")
	}
	return nil
}

// Alphanum requires letters and digits only.
//
//tagman:rule alphanum
func Alphanum[S ~string](v S) error {
	if !all(string(v), func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return fmt.Errorf("must contain only letters and digits")
	}
	return nil
}

// Numeric requires a decimal number, such as 42, -7 or 3.14.
//
//tagman:rule numeric
func Numeric[S ~string](v S) error {
	s := string(v)
	if s != "" && (s[0] == '-' || s[0] == '+') {
		s = s[1:] // one sign
	}
	whole, frac, dot := strings.Cut(s, ".")
	if !digits(whole) || dot && !digits(frac) {
		return fmt.Errorf("must be a number")
	}
	return nil
}

// digits reports whether s is a non-empty run of ASCII digits.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Lowercase requires no upper-case letters.
//
//tagman:rule lowercase
func Lowercase[S ~string](v S) error {
	if string(v) != strings.ToLower(string(v)) {
		return fmt.Errorf("must be lower case")
	}
	return nil
}

// Uppercase requires no lower-case letters.
//
//tagman:rule uppercase
func Uppercase[S ~string](v S) error {
	if string(v) != strings.ToUpper(string(v)) {
		return fmt.Errorf("must be upper case")
	}
	return nil
}

// Contains: contains=@ requires that text.
//
//tagman:rule contains
func Contains[S ~string](v S, sub string) error {
	if !strings.Contains(string(v), sub) {
		return fmt.Errorf("must contain %q", sub)
	}
	return nil
}

// StartsWith: startswith=https:// requires that prefix.
//
//tagman:rule startswith
func StartsWith[S ~string](v S, prefix string) error {
	if !strings.HasPrefix(string(v), prefix) {
		return fmt.Errorf("must start with %q", prefix)
	}
	return nil
}

// EndsWith: endswith=.pdf requires that suffix.
//
//tagman:rule endswith
func EndsWith[S ~string](v S, suffix string) error {
	if !strings.HasSuffix(string(v), suffix) {
		return fmt.Errorf("must end with %q", suffix)
	}
	return nil
}

// count spells n things: "1 item", "3 items".
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

// all reports whether s is not empty and f holds for each of its runes.
func all(s string, f func(rune) bool) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !f(r) {
			return false
		}
	}
	return true
}
