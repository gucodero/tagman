package gen

import (
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pendingInput is a struct to validate, in the packages that use identifiers
// of another generator.
const pendingInput = "type Input struct {\n\tName string `validate:\"required\"`\n}\n"

// newmanOnly accepts the identifiers that the tests take as those of a later
// generator: newmanX, and the constructors NewX of any package.
func newmanOnly(name string) bool {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	return strings.HasPrefix(name, "newman") || strings.HasPrefix(name, "New")
}

// messages returns the messages of diags, which must all be TM001.
func messages(t *testing.T, diags Diagnostics) []string {
	t.Helper()
	var out []string
	for _, d := range diags {
		if d.Code != "TM001" {
			t.Errorf("diagnostic %s, want TM001: %s", d.Code, d.Message)
		}
		out = append(out, d.Message)
	}
	return out
}

// TestPending checks which errors of loading Config.Pending leaves out: the
// "undefined" ones of the identifiers it accepts, however the code uses
// them, and no other.
func TestPending(t *testing.T) {
	users := "package users\n\ntype Controller struct{ Name string }\n\nfunc (c *Controller) Run() {}\n"
	for _, tt := range []struct {
		name string
		// main is the code of the package of the module root, after its
		// package clause and pendingInput; users, the one of stale/users.
		main, users string
		pending     func(string) bool
		// asked are the names that Pending must receive, and want the
		// messages of the errors that are left.
		asked, want []string
	}{
		{name: "call", pending: newmanOnly, asked: []string{"newmanStart"},
			main: "func f() error {\n\tif err := newmanStart(); err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}\n"},
		{name: "generic", pending: newmanOnly, asked: []string{"newmanInstance"},
			main: "type Svc struct{}\n\nfunc f() *Svc {\n\ts := newmanInstance[*Svc]()\n\ts.Run()\n\tt, err := newmanInstance[Input]()\n\t_ = err\n\tprintln(t.Name)\n\treturn s\n}\n"},
		{name: "value", pending: newmanOnly, asked: []string{"newmanStart", "newmanCount"},
			main: "var start = newmanStart\n\nvar count int = newmanCount\n\nfunc f() int { return count + newmanCount }\n"},
		{name: "method value", pending: newmanOnly, asked: []string{"newmanContainer"},
			main: "var run = newmanContainer.Run\n\nfunc f() { run(); newmanContainer.Close() }\n"},
		{name: "type", pending: newmanOnly, asked: []string{"newmanContainer"},
			main: "type App struct {\n\tC *newmanContainer\n\tIn Input\n}\n\nvar c *newmanContainer\n\nfunc f(x newmanContainer) int { return x.Size + c.Size + len(App{}.C.Names) }\n"},
		{name: "qualified", pending: func(name string) bool { return name == "users.NewController" }, asked: []string{"users.NewController"},
			main: "import \"stale/users\"\n\nvar c = users.NewController()\n\nvar d *users.Controller = users.NewController()\n\nfunc f() { c.Run(); d.Run() }\n", users: users},
		{name: "renamed import", pending: newmanOnly, asked: []string{"u.NewController"},
			main: "import u \"stale/users\"\n\nfunc f() { c := u.NewController(); c.Run() }\n", users: users},
		{name: "own package", pending: newmanOnly, asked: []string{"NewController", "users.NewController"},
			main: "import \"stale/users\"\n\nfunc f() { users.Default.Run(); users.NewController().Run() }\n", users: users + "\nvar Default = NewController()\n"},
		{name: "rejected", pending: func(name string) bool { return name == "newmanStart" }, asked: []string{"newmanStart", "newmanStrat", "users.NewController"},
			main: "import \"stale/users\"\n\nfunc f() error { return newmanStart() }\n\nfunc g() error { return newmanStrat() }\n\nvar c = users.NewController()\n", users: users,
			want: []string{"undefined: newmanStrat", "undefined: users.NewController"}},
		{name: "other errors", pending: func(string) bool { return true }, asked: []string{"newmanStart"},
			main: "func f() error { return newmanStart() }\n\nvar n int = \"a\"\n\nfunc g() { x := 1 }\n\nfunc h() { Input{}.Missing() }\n",
			want: []string{
				`cannot use "a" (untyped string constant) as int value in variable declaration`,
				"declared and not used: x",
				"Input{}.Missing undefined (type Input has no field or method Missing)",
			}},
		// What the compiler derives from a pending type is reported: these
		// are the known cases.
		{name: "promoted", pending: newmanOnly, asked: []string{"newmanContainer"},
			main: "type Emb struct{ newmanContainer }\n\nfunc f(e Emb) int { return e.Size }\n",
			want: []string{"e.Size undefined (type Emb has no field or method Size)"}},
		{name: "import of a type argument", pending: newmanOnly, asked: []string{"newmanBox"},
			main: "import \"stale/users\"\n\nvar box newmanBox[users.Controller]\n", users: users,
			want: []string{`"stale/users" imported and not used`}},
		{name: "nil", asked: nil,
			main: "func f() error { return newmanStart() }\n\nvar c = newmanInstance[Input]()\n",
			want: []string{"undefined: newmanStart", "undefined: newmanInstance"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, write := module(t)
			imports, rest := "", tt.main
			if strings.HasPrefix(rest, "import ") {
				imports, rest, _ = strings.Cut(rest, "\n\n")
				imports += "\n\n"
			}
			write("a.go", "package stale\n\n"+imports+pendingInput+"\n"+rest)
			if tt.users != "" {
				write("users/users.go", tt.users)
			}
			var asked []string
			cfg := Config{Dir: dir, Patterns: []string{"./..."}, NoVerify: true}
			if tt.pending != nil {
				cfg.Pending = func(name string) bool {
					asked = append(asked, name)
					return tt.pending(name)
				}
			}
			res, err := generate(cfg)
			for _, name := range tt.asked {
				if !slices.Contains(asked, name) {
					t.Errorf("Pending was asked for %q, want also %q", asked, name)
				}
			}
			if len(tt.want) > 0 {
				diags, ok := asDiags(err)
				if !ok {
					t.Fatalf("Run = %v, want diagnostics", err)
				}
				got := messages(t, diags)
				slices.Sort(got)
				want := slices.Sorted(slices.Values(tt.want))
				if !slices.Equal(got, want) {
					t.Errorf("errors:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Files) != 1 || !strings.Contains(string(res.Files[0].Source), "rules.Required(v.Name)") {
				t.Errorf("files = %+v", res.Files)
			}
		})
	}
}

// TestPendingBuilds checks that what tagman generates for packages with
// pending identifiers is what it generates once they exist, in the packages
// of the patterns and in those they import, and that it compiles with the
// file of the other generator.
func TestPendingBuilds(t *testing.T) {
	dir, write := module(t)
	write("model/model.go", "package model\n\ntype User struct {\n\tName string `validate:\"required\"`\n}\n\nvar Default = NewUser()\n")
	write("a.go", "package main\n\nimport (\n\t\"fmt\"\n\n\t\"stale/model\"\n)\n\n"+
		"type Item struct {\n\tSKU string `json:\"sku\" validate:\"required\"`\n}\n\n"+
		"type Body struct {\n\tUser  model.User `json:\"user\"`\n\tItems []Item     `json:\"items\" validate:\"min=1\"`\n\tc     *newmanContainer\n\tSkip  newmanContainer `validate:\"-\"`\n}\n\n"+
		"func main() {\n\tif err := newmanStart(); err != nil {\n\t\tfmt.Println(err)\n\t}\n\tb := newmanInstance[*Body]()\n\tfmt.Println(b.Validate(), b.c.Size, model.NewUser().Validate())\n}\n")
	later := map[string]string{
		"newman_gen.go":       "package main\n\ntype newmanContainer struct{ Size int }\n\nfunc newmanStart() error { return nil }\n\nfunc newmanInstance[T any]() T {\n\tvar zero T\n\treturn zero\n}\n",
		"model/newman_gen.go": "package model\n\nfunc NewUser() *User { return &User{} }\n",
	}

	generateAll := func(pending func(string) bool) map[string]string {
		t.Helper()
		res, err := generate(Config{Dir: dir, Patterns: []string{"."}, Pending: pending, NoVerify: pending != nil})
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[string]string)
		for _, f := range res.Files {
			out[f.Path] = string(f.Source)
		}
		if err := res.Write(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	// Verifying too: the tolerance is the same.
	if res, err := generate(Config{Dir: dir, Patterns: []string{"."}, Pending: newmanOnly}); err != nil || len(res.Files) != 1 {
		t.Fatalf("with verification: %v", err)
	}
	pending := generateAll(newmanOnly)
	src := pending[filepath.Join(dir, Filename)]
	for _, want := range []string{"func (v Body) Validate() error", "v.User.Validate()", "rules.MinSlice(v.Items, 1)", "func (v Item) Validate() error"} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code has no %s:\n%s", want, src)
		}
	}
	if strings.Contains(src, "v.c") || strings.Contains(src, "v.Skip") {
		t.Errorf("generated code validates a field of a pending type:\n%s", src)
	}

	// Once the other generator wrote its files, tagman generates the same.
	for name, src := range later {
		write(name, src)
	}
	if declared := generateAll(nil); !maps.Equal(pending, declared) {
		t.Errorf("generated with pending identifiers:\n%v\nand once declared:\n%v", pending, declared)
	}
	if res, err := generate(Config{Dir: dir, Patterns: []string{"./model"}}); err != nil {
		t.Fatal(err)
	} else if err := res.Write(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("go build of the module: %v\n%s", err, b)
	}
}

// TestPendingVerify checks that verification leaves out the same errors as
// loading, and still reports a wrong use of Validate.
func TestPendingVerify(t *testing.T) {
	const b = "type B struct{ X int }\n\n"
	for _, tt := range []struct {
		name, src string
		pending   func(string) bool
		want      string
	}{
		// Verification reports the errors about Validate, by their text.
		{name: "accepted", pending: newmanOnly,
			src: "func f() error { return newmanValidateAll(NewValidator()) }\n"},
		{name: "rejected", pending: func(name string) bool { return name == "newmanValidateAll" },
			src:  "func f() error { return newmanValidateAll(NewValidator()) }\n",
			want: "undefined: NewValidator"},
		{name: "nil",
			src:  "func f() error { return newmanValidateAll() }\n",
			want: "undefined: newmanValidateAll"},
		{name: "wrong Validate", pending: newmanOnly,
			src:  b + "func f(b B) error { newmanStart(); return b.Validate() }\n",
			want: "b.Validate undefined (type B has no field or method Validate)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, write := module(t)
			write("a.go", "package stale\n\n"+pendingInput+"\n"+tt.src)
			res, err := generate(Config{Dir: dir, Pending: tt.pending})
			if tt.want == "" {
				if err != nil || len(res.Files) != 1 {
					t.Errorf("Run = %v, want a file", err)
				}
				return
			}
			diags, ok := asDiags(err)
			if got := messages(t, diags); !ok || !slices.Equal(got, []string{tt.want}) {
				t.Errorf("Run = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestPendingType checks that a field with a tag, or a rule, whose type
// uses a pending identifier is reported: tagman would choose the functions
// of the rules from a type that it does not know.
func TestPendingType(t *testing.T) {
	const decls = "type My newmanType\n\ntype Alias = newmanType\n\ntype Deps struct{ c *newmanType }\n\ntype Iface interface{ newmanIface }\n\ntype Box[T any] struct{ V T }\n\ntype List []newmanType\n\n" +
		"type Chain[T any] struct{ Next *Chain[T]; V T }\n\ntype Tree[T any] struct {\n\tKids []Tree[T]\n\tM    map[string]*Tree[Chain[T]]\n}\n"
	for _, tt := range []struct{ name, src, want string }{
		{"direct", "type A struct {\n\tC newmanType `validate:\"required\"`\n}\n", "field C of A"},
		{"pointer", "import \"stale/users\"\n\ntype A struct {\n\tC *users.Generated `validate:\"required\"`\n}\n", "field C of A"},
		{"slice", "type A struct {\n\tC []newmanType `validate:\"min=1\"`\n}\n", "field C of A"},
		{"map", "type A struct {\n\tC map[string]newmanType `validate:\"dive,required\"`\n}\n", "field C of A"},
		{"defined", "type A struct {\n\tC My `validate:\"required\"`\n}\n", "field C of A"},
		{"alias", "type A struct {\n\tC Alias `validate:\"required\"`\n}\n", "field C of A"},
		{"struct", "type A struct {\n\tC Deps `validate:\"required\"`\n}\n", "field C of A"},
		{"interface", "type A struct {\n\tC Iface `validate:\"required\"`\n}\n", "field C of A"},
		{"type argument", "type A struct {\n\tC Box[newmanType] `validate:\"required\"`\n}\n", "field C of A"},
		{"named slice", "type A struct {\n\tC List `validate:\"min=1\"`\n}\n", "field C of A"},
		{"instantiation cycle", "type A struct {\n\tC *Tree[newmanType] `validate:\"required\"`\n}\n", "field C of A"},
		{"rule", "//tagman:rule known\nfunc Known(v newmanType) error { return nil }\n", "rule known (Known)"},
		{"rule constraint", "//tagman:rule known\nfunc Known[T newmanIface](v T) error { return nil }\n", "rule known (Known)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, write := module(t)
			imports, rest := "", tt.src
			if strings.HasPrefix(rest, "import ") {
				imports, rest, _ = strings.Cut(rest, "\n\n")
				imports += "\n\n"
			}
			write("a.go", "package stale\n\n"+imports+decls+"\n"+rest)
			write("users/users.go", "package users\n")
			_, err := generate(Config{Dir: dir, Pending: func(string) bool { return true }, NoVerify: true})
			diags, ok := asDiags(err)
			if !ok || len(diags) != 1 || diags[0].Code != "TM004" || !strings.HasPrefix(diags[0].Message, tt.want+": ") || filepath.Base(diags[0].File) != "a.go" {
				t.Errorf("Run = %v, want TM004 of %s", err, tt.want)
			}
		})
	}

	// A type with an instantiation cycle, which the type checker does not
	// report once a pending identifier gave it an error: the walk ends.
	t.Run("cycle without pending types", func(t *testing.T) {
		dir, write := module(t)
		write("a.go", "package stale\n\ntype Chain[T any] struct{ Next *Chain[T]; V T }\n\n"+
			"type Tree[T any] struct {\n\tKids []Tree[T]\n\tM    map[string]*Tree[Chain[T]]\n}\n\n"+
			"type A struct {\n\tC *Tree[string] `validate:\"required\"`\n}\n\nfunc f() { newmanStart() }\n")
		done := make(chan error, 1)
		go func() {
			_, err := generate(Config{Dir: dir, Pending: newmanOnly, NoVerify: true})
			done <- err
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run = %v, want no error", err)
			}
		case <-time.After(time.Minute):
			t.Fatal("Run does not end")
		}
	})

	// Without a tag the field is not validated, and the others are.
	dir, write := module(t)
	write("a.go", "package stale\n\n"+decls+"\ntype Item struct {\n\tSKU string `validate:\"required\"`\n}\n\n"+
		"type A struct {\n\tC     newmanType\n\tD     []newmanType\n\tE     Deps\n\tF     newmanType `validate:\"-\"`\n\tItems []Item\n\tName  string `validate:\"required\"`\n}\n")
	res, err := generate(Config{Dir: dir, Pending: newmanOnly, NoVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	src := string(res.Files[0].Source)
	if !strings.Contains(src, "rules.Required(v.Name)") || !strings.Contains(src, "range v.Items") {
		t.Errorf("generated code does not validate the known fields:\n%s", src)
	}
	for _, field := range []string{"v.C", "v.D", "v.E", "v.F"} {
		if strings.Contains(src, field) {
			t.Errorf("generated code validates %s, of a pending type:\n%s", field, src)
		}
	}
}

// TestHeader checks that Header and IsGenerated are those of the files that
// tagman writes.
func TestHeader(t *testing.T) {
	dir, write := module(t)
	write("a.go", "package stale\n\n"+pendingInput)
	res, err := generate(Config{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	src := res.Files[0].Source
	if first, _, _ := strings.Cut(string(src), "\n"); first != Header || Header != "// Code generated by tagman. DO NOT EDIT." {
		t.Errorf("first line = %q, Header = %q", first, Header)
	}
	if !IsGenerated(src) || IsGenerated([]byte("package stale\n")) || IsGenerated([]byte("// "+Header+"\n")) {
		t.Error("IsGenerated does not tell a generated file by its first line")
	}
}
