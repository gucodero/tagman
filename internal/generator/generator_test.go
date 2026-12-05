package generator

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/go/packages"
)

var update = flag.Bool("update", false, "rewrite the golden files of the fixtures")

// golden compares got with testdata/<name>.golden, or rewrites it with
// -update.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s; run go test ./internal/generator -update and review the diff. Got:\n%s", path, got)
	}
}

func run(t *testing.T, name string) (*Result, error) {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return Run(Config{Dir: dir, Patterns: []string{"./..."}})
}

// overlay writes an overlay file for the go command with the generated files
// of res, which the tests compile without writing them in testdata.
func overlay(t *testing.T, res *Result) (string, map[string][]byte) {
	t.Helper()
	files := make(map[string][]byte)
	replace := make(map[string]string)
	tmp := t.TempDir()
	for i, f := range res.Files {
		if f.Source == nil {
			continue
		}
		files[f.Path] = f.Source
		p := filepath.Join(tmp, strings.Repeat("x", i+1)+".go")
		if err := os.WriteFile(p, f.Source, 0o644); err != nil {
			t.Fatal(err)
		}
		replace[f.Path] = p
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path, files
}

func TestOK(t *testing.T) {
	for _, name := range []string{"ok", "edge"} {
		t.Run(name, func(t *testing.T) { testOK(t, name) })
	}
}

// testOK generates the fixture name, compares the result with its golden
// file, and runs the tests of the fixture with the generated files.
func testOK(t *testing.T, name string) {
	res, err := run(t, name)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, f := range res.Files {
		rel, _ := filepath.Rel(filepath.Join("testdata", name), f.Path)
		if abs, err := filepath.Abs(filepath.Join("testdata", name)); err == nil {
			rel, _ = filepath.Rel(abs, f.Path)
		}
		out.WriteString("== " + filepath.ToSlash(rel) + "\n")
		out.Write(f.Source)
	}
	golden(t, name, out.String())

	// The generated code compiles and validates as the fixture's test expects.
	overlayPath, files := overlay(t, res)
	pkgs, err := packages.Load(&packages.Config{
		Mode:    packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo,
		Dir:     filepath.Join("testdata", name),
		Overlay: files,
	}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			t.Errorf("generated code does not compile: %s", e)
		}
	})
	cmd := exec.Command("go", "test", "-count=1", "-overlay", overlayPath, "./...")
	cmd.Dir = filepath.Join("testdata", name)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("go test of the fixture: %v\n%s", err, b)
	}
}

func TestDiagnostics(t *testing.T) {
	for _, name := range []string{"badrules", "badtags"} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, name)
			diags, ok := AsDiagnostics(err)
			if !ok {
				t.Fatalf("Run = %v, want diagnostics", err)
			}
			abs, _ := filepath.Abs(filepath.Join("testdata", name))
			golden(t, name, diags.Format(abs)+"\n")
		})
	}
}

// module writes a module that requires tagman from this repository, and
// returns its directory and a function that writes files in it.
func module(t *testing.T) (string, func(name, src string)) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, src string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wd, _ := os.Getwd()
	root := filepath.Join(wd, "..", "..")
	write("go.mod", "module stale\n\ngo 1.26.0\n\nrequire github.com/gucodero/tagman v0.0.0\n\nreplace github.com/gucodero/tagman => "+root+"\n")
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.sum", string(sum))
	return dir, write
}

// TestOtherPackage checks that a struct with tags of a package outside the
// patterns is validated where it is held, though its generated file is left
// out while loading.
func TestOtherPackage(t *testing.T) {
	dir, write := module(t)
	write("model/model.go", "package model\n\ntype User struct {\n\tName string `validate:\"required\"`\n}\n\ntype Plain struct{ X int }\n")
	write("api/api.go", "package api\n\nimport \"stale/model\"\n\ntype Body struct {\n\tUser  model.User\n\tPlain model.Plain\n}\n")
	res, err := Run(Config{Dir: dir, Patterns: []string{"./api"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || !strings.Contains(string(res.Files[0].Source), "v.User.Validate()") || strings.Contains(string(res.Files[0].Source), "v.Plain") {
		t.Errorf("files = %d:\n%s", len(res.Files), res.Files[0].Source)
	}
}

func TestStale(t *testing.T) {
	dir, write := module(t)
	write("a.go", "package stale\n\ntype A struct{ X int }\n")
	write(Filename, "// Code generated by tagman. DO NOT EDIT.\n\npackage stale\n")

	res, err := Run(Config{Dir: dir, Patterns: []string{"."}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Source != nil {
		t.Fatalf("files = %+v, want the stale file to remove", res.Files)
	}
	if err := res.Write(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, Filename)); !os.IsNotExist(err) {
		t.Errorf("stale file not removed: %v", err)
	}

	// A hand-written file with the same name is left alone.
	write(Filename, "package stale\n")
	if res, err = Run(Config{Dir: dir, Patterns: []string{"."}}); err != nil || len(res.Files) != 0 {
		t.Errorf("hand-written file: files = %+v, err = %v", res.Files, err)
	}
}

// TestRuleElsewhere checks that a tag may name a rule of a package of the
// module that the struct does not import, and the rules that the generated
// code could not call (TM206).
func TestRuleElsewhere(t *testing.T) {
	dir, write := module(t)
	write("checks/checks.go", "package checks\n\nimport \"errors\"\n\n//tagman:rule even\nfunc Even(v int) error {\n\tif v%2 != 0 {\n\t\treturn errors.New(\"must be even\")\n\t}\n\treturn nil\n}\n")
	write("dto/dto.go", "package dto\n\ntype A struct {\n\tN int `validate:\"even\"`\n}\n")
	res, err := Run(Config{Dir: dir, Patterns: []string{"./dto"}})
	if err != nil {
		t.Fatal(err)
	}
	if src := string(res.Files[0].Source); !strings.Contains(src, "checks.Even(v.N)") || !strings.Contains(src, `"stale/checks"`) {
		t.Errorf("generated:\n%s", src)
	}

	for _, tt := range []struct{ name, file, src, want string }{
		{"main", "cmd/x/main.go", "package main\n\n//tagman:rule bad\nfunc Bad(v int) error { return nil }\n\nfunc main() {}\n", "it is in a main package"},
		{"internal", "other/internal/chk/chk.go", "package chk\n\n//tagman:rule bad\nfunc Bad(v int) error { return nil }\n", "internal package that stale/dto cannot import"},
		{"cycle", "svc/svc.go", "package svc\n\nimport \"stale/dto\"\n\nvar _ dto.A\n\n//tagman:rule bad\nfunc Bad(v int) error { return nil }\n", "would make a cycle"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, write := module(t)
			write("dto/dto.go", "package dto\n\ntype A struct {\n\tN int `validate:\"bad\"`\n}\n")
			write(tt.file, tt.src)
			_, err := Run(Config{Dir: dir, Patterns: []string{"./dto"}})
			diags, ok := AsDiagnostics(err)
			if !ok || len(diags) != 1 || diags[0].Code != "TM206" || !strings.Contains(strings.Join(diags[0].Details, " "), tt.want) {
				t.Errorf("Run = %v, want TM206 with %q", err, tt.want)
			}
		})
	}
}

// TestStaleContext checks that an out-of-date tagman_gen.go of a package
// outside the patterns does not hide the Validate that it will get.
func TestStaleContext(t *testing.T) {
	dir, write := module(t)
	write("model/model.go", "package model\n\ntype User struct {\n\tName string `validate:\"required\"`\n}\n")
	write("model/"+Filename, "// Code generated by tagman. DO NOT EDIT.\n\npackage model\n")
	write("api/api.go", "package api\n\nimport \"stale/model\"\n\ntype Body struct{ User model.User }\n\nfunc Check(b Body) error { return b.User.Validate() }\n")
	res, err := Run(Config{Dir: dir, Patterns: []string{"./api"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.Files[0].Source), "v.User.Validate()") {
		t.Errorf("generated:\n%s", res.Files[0].Source)
	}
}

// TestVerify checks that a call of Validate on a type that does not get one
// is reported once the generated code is checked.
func TestVerify(t *testing.T) {
	dir, write := module(t)
	write("a.go", "package stale\n\ntype A struct {\n\tX string `validate:\"required\"`\n}\n\ntype B struct{ X int }\n\nfunc f(b B) error { return b.Validate() }\n")
	_, err := Run(Config{Dir: dir})
	diags, ok := AsDiagnostics(err)
	if !ok || len(diags) != 1 || diags[0].Code != "TM001" || !strings.Contains(diags[0].Message, "Validate") {
		t.Errorf("Run = %v, want TM001 about Validate", err)
	}
}

// TestConditional checks that a struct with tags in a file with build
// constraints is reported, as tagman_gen.go builds without them.
func TestConditional(t *testing.T) {
	dir, write := module(t)
	write("a.go", "//go:build extra\n\npackage stale\n\ntype A struct {\n\tX string `validate:\"required\"`\n}\n")
	_, err := Run(Config{Dir: dir, Tags: []string{"extra"}})
	diags, ok := AsDiagnostics(err)
	if !ok || len(diags) != 1 || diags[0].Code != "TM305" {
		t.Errorf("Run = %v, want TM305", err)
	}
}

// TestCheckAndWrite checks the statuses of Check, and that Write leaves a
// file that is up to date untouched.
func TestCheckAndWrite(t *testing.T) {
	dir, write := module(t)
	write("a.go", "package stale\n\ntype A struct {\n\tX string `validate:\"required\"`\n}\n")
	path := filepath.Join(dir, Filename)
	status := func() []FileStatus {
		t.Helper()
		res, err := Run(Config{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		st, err := res.Check()
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := status(); len(st) != 1 || st[0].Status != Missing {
		t.Errorf("before generating: %+v, want missing", st)
	}
	res, err := Run(Config{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Write(); err != nil {
		t.Fatal(err)
	}
	if st := status(); len(st) != 0 {
		t.Errorf("after generating: %+v, want none", st)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := res.Write(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("Write rewrote an up-to-date file: %v", err)
	}
	write(Filename, "// Code generated by tagman. DO NOT EDIT.\n\npackage stale\n")
	if st := status(); len(st) != 1 || st[0].Status != OutOfDate {
		t.Errorf("edited: %+v, want out-of-date", st)
	}
	write("a.go", "package stale\n\ntype A struct{ X string }\n")
	if st := status(); len(st) != 1 || st[0].Status != Stale {
		t.Errorf("no longer generated: %+v, want stale", st)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 4 {
		t.Errorf("leftover temporary files: %v", entries)
	}
}
