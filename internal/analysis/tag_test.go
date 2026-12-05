package analysis

import (
	"reflect"
	"testing"
)

func TestParseTag(t *testing.T) {
	levels, err := parseTag("omitempty,oneof=a 'b c' d,dive,omitempty,min=1,dive,required")
	if err != nil {
		t.Fatal(err)
	}
	want := []level{
		{omitEmpty: true, rules: []ruleUse{{name: "oneof", args: []string{"a", "b c", "d"}}}},
		{omitEmpty: true, rules: []ruleUse{{name: "min", args: []string{"1"}}}},
		{rules: []ruleUse{{name: "required"}}},
	}
	if !reflect.DeepEqual(levels, want) {
		t.Errorf("parseTag = %+v", levels)
	}
	for _, bad := range []string{"", " ", "required,", ",x", "a ,b", "omitempty=1", "x,omitempty", "dive", "a,-", "max=", "oneof='a", "dive=1"} {
		if _, err := parseTag(bad); err == nil {
			t.Errorf("parseTag(%q) succeeded", bad)
		}
	}
}

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string][]string{
		"a  b":     {"a", "b"},
		"''":       {""},
		"'x y'z":   {"x yz"},
		" a ":      {"a"},
		"it''s ok": {"its", "ok"},
	} {
		got, err := splitArgs(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("splitArgs(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
