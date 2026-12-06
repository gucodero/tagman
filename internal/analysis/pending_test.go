package analysis

import "testing"

func TestUndefinedName(t *testing.T) {
	for msg, want := range map[string]string{
		"undefined: newmanStart":                                  "newmanStart",
		"undefined: users.NewController":                          "users.NewController",
		"undefined: users.Newcontroller (but have NewController)": "users.Newcontroller",
		"undefined: ñandú":                                        "ñandú",
		"x.Start undefined (type T has no field or method Start)": "",
		"undefined: ":                        "",
		"undefined: a.b.c":                   "",
		"undefined: method Start":            "",
		"declared and not used: newmanStart": "",
		`could not import users (undefined: users.NewController)`: "",
		"cannot use undefined: newmanStart":                       "",
		"undefined: users.NewController undefined: newmanStart":   "",
		"undefined: users.": "",
	} {
		if got, ok := undefinedName(msg); got != want || ok != (want != "") {
			t.Errorf("undefinedName(%q) = %q, %v; want %q", msg, got, ok, want)
		}
	}
}
