package generator

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
	res, err := run(t, "ok")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, f := range res.Files {
		rel, _ := filepath.Rel(filepath.Join("testdata", "ok"), f.Path)
		if abs, err := filepath.Abs(filepath.Join("testdata", "ok")); err == nil {
			rel, _ = filepath.Rel(abs, f.Path)
		}
		out.WriteString("== " + filepath.ToSlash(rel) + "\n")
		out.Write(f.Source)
	}
	golden(t, "ok", out.String())

	// The generated code compiles and validates as the fixture's test expects.
	overlayPath, files := overlay(t, res)
	pkgs, err := packages.Load(&packages.Config{
		Mode:    packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo,
		Dir:     filepath.Join("testdata", "ok"),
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
	cmd.Dir = filepath.Join("testdata", "ok")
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
