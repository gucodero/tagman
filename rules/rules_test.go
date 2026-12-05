package rules

import "testing"

func TestRules(t *testing.T) {
	type named string
	type ints []int
	tests := []struct {
		name string
		err  error
		ok   bool
	}{
		{"required string", Required("x"), true},
		{"required empty string", Required(""), false},
		{"required zero int", Required(0), false},
		{"required nil pointer", Required[*int](nil), false},
		{"required struct", Required(struct{ A int }{1}), true},
		{"required zero struct", Required(struct{ A int }{}), false},
		{"required slice", RequiredSlice(ints{1}), true},
		{"required empty slice", RequiredSlice([]int{}), false},
		{"required nil map", RequiredMap[map[string]int](nil), false},
		{"required map", RequiredMap(map[string]int{"a": 1}), true},

		{"min number", MinNumber(3, 3), true},
		{"min number below", MinNumber(2.5, 3), false},
		{"min string runes", MinString("ñandú", 5), true},
		{"min string below", MinString(named("ab"), 3), false},
		{"min slice", MinSlice([]int{1}, 2), false},
		{"min map", MinMap(map[int]int{1: 1}, 1), true},
		{"max number", MaxNumber(int8(5), 4), false},
		{"max string", MaxString("abc", 3), true},
		{"max slice", MaxSlice([]int{1, 2}, 1), false},
		{"max map", MaxMap(map[int]int{}, 0), true},
		{"len string", LenString("ñ", 1), true},
		{"len slice", LenSlice([]int{1}, 2), false},
		{"len map", LenMap(map[int]int{1: 1}, 1), true},

		{"gt", Gt(1, 0), true},
		{"gt equal", Gt(0, 0), false},
		{"gte equal", Gte(0, 0), true},
		{"lt", Lt(5, 5), false},
		{"lte", Lte(5, 5), true},
		{"eq", Eq("a", "a"), true},
		{"ne", Ne(0, 0), false},
		{"oneof", OneOf(named("b"), "a", "b"), true},
		{"oneof missing", OneOf(3, 1, 2), false},

		{"email", Email("ana.maria+tag@mail.example.com"), true},
		{"email utf-8", Email("josé@exämple.com"), true},
		{"email no at", Email("ana"), false},
		{"email no domain dot", Email("ana@localhost"), false},
		{"email display name", Email("Ana <ana@example.com>"), false},
		{"email double dot", Email("ana..b@example.com"), false},
		{"email leading dot", Email(".ana@example.com"), false},
		{"email hyphen label", Email("ana@-example.com"), false},
		{"email empty label", Email("ana@example..com"), false},
		{"email space", Email("an a@example.com"), false},
		{"url", URL("https://example.com/a?b=c"), true},
		{"url relative", URL("/a/b"), false},
		{"url no scheme", URL("example.com"), false},
		{"uuid", UUID("123e4567-E89B-12d3-a456-426614174000"), true},
		{"uuid short", UUID("123e4567-e89b-12d3-a456-42661417400"), false},
		{"uuid bad char", UUID("123e4567-e89b-12d3-a456-42661417400g"), false},
		{"ip v4", IP("192.168.0.1"), true},
		{"ip v6", IP("::1"), true},
		{"ip bad", IP("300.1.1.1"), false},
		{"alpha", Alpha("Ñandú"), true},
		{"alpha digit", Alpha("a1"), false},
		{"alpha empty", Alpha(""), false},
		{"alphanum", Alphanum("a1"), true},
		{"alphanum dash", Alphanum("a-1"), false},
		{"numeric", Numeric("-3.14"), true},
		{"numeric int", Numeric("42"), true},
		{"numeric exponent", Numeric("1e5"), false},
		{"numeric nan", Numeric("NaN"), false},
		{"numeric two signs", Numeric("-+3"), false},
		{"numeric plus", Numeric("+3"), true},
		{"numeric dot only", Numeric("3."), false},
		{"lowercase", Lowercase("abc-1"), true},
		{"lowercase upper", Lowercase("aBc"), false},
		{"uppercase", Uppercase("ABC"), true},
		{"contains", Contains("hello", "ll"), true},
		{"startswith", StartsWith("https://x", "http://"), false},
		{"endswith", EndsWith("a.pdf", ".pdf"), true},
	}
	for _, tt := range tests {
		if got := tt.err == nil; got != tt.ok {
			t.Errorf("%s: err = %v, want ok = %v", tt.name, tt.err, tt.ok)
		}
	}
}

func TestMessages(t *testing.T) {
	for err, want := range map[error]string{
		Required(""):             "is required",
		MinNumber(1, 3):          "must be at least 3",
		MinString("a", 3):        "must have at least 3 characters",
		MaxSlice([]int{1, 2}, 1): "must have at most 1 item",
		LenString("ab", 3):       "must have exactly 3 characters",
		OneOf("x", "a", "b"):     "must be one of: a, b",
		Contains("abc", "z"):     `must contain "z"`,
	} {
		if err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}
