package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// module writes a module that requires tagman from this repository, with
// one struct to validate, and makes it the working directory.
func module(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{
		"go.mod": "module cli\n\ngo 1.26.0\n\nrequire github.com/gucodero/tagman v0.0.0\n\nreplace github.com/gucodero/tagman => " + root + "\n",
		"go.sum": string(sum),
		"a.go":   "package cli\n\ntype A struct {\n\tX string `validate:\"required\"`\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return dir
}

func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestGenerateAndCheck(t *testing.T) {
	dir := module(t)
	if code, _, stderr := runCLI("-check"); code != 1 || !strings.Contains(stderr, "tagman_gen.go does not exist") {
		t.Errorf("-check before generating = %d, %q", code, stderr)
	}
	if code, stdout, stderr := runCLI("-dry-run"); code != 0 || !strings.Contains(stdout, "func (v A) Validate() error") {
		t.Errorf("-dry-run = %d, %q, %q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "tagman_gen.go")); !os.IsNotExist(err) {
		t.Errorf("-dry-run wrote a file: %v", err)
	}
	if code, _, stderr := runCLI(); code != 0 || !strings.Contains(stderr, "wrote tagman_gen.go (1 types)") {
		t.Errorf("generate = %d, %q", code, stderr)
	}
	if code, _, stderr := runCLI("-check"); code != 0 || stderr != "" {
		t.Errorf("-check after generating = %d, %q", code, stderr)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package cli\n\ntype A struct{ X string }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI("-check"); code != 1 || !strings.Contains(stderr, "no longer generated") {
		t.Errorf("-check with a stale file = %d, %q", code, stderr)
	}
}

func TestDiagnostics(t *testing.T) {
	dir := module(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package cli\n\ntype A struct {\n\tX int `validate:\"email\"`\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI(); code != 1 || !strings.HasPrefix(stderr, "a.go:4:2: tagman: field X of A: rule email does not accept int (TM202)") {
		t.Errorf("run = %d, %q", code, stderr)
	}
}

func TestFlags(t *testing.T) {
	for _, tt := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"-explain", "tm201"}, 0, "TM201 (error)"},
		{[]string{"-explain", "all"}, 0, "TM901  "},
		{[]string{"-explain", "TM999"}, 2, ""},
		{[]string{"-check", "-dry-run"}, 2, ""},
		{[]string{"-json", "-dry-run"}, 2, ""},
		{[]string{"-inspect", "-dry-run"}, 2, ""},
		{[]string{"-nope"}, 2, ""},
	} {
		code, stdout, _ := runCLI(tt.args...)
		if code != tt.code || !strings.Contains(stdout, tt.out) {
			t.Errorf("tagman %s = %d, %q; want %d with %q", strings.Join(tt.args, " "), code, stdout, tt.code, tt.out)
		}
	}
}

func TestJSON(t *testing.T) {
	dir := module(t)
	type outcome struct {
		Version     int
		OK          bool
		Diagnostics []struct{ File, Code, Severity, Doc string }
		Files       []struct {
			File, Status string
			Types        int
		}
		Program *struct{ Structs []struct{ Name string } }
	}
	decode := func(args ...string) (int, outcome) {
		t.Helper()
		code, stdout, stderr := runCLI(args...)
		if stderr != "" {
			t.Errorf("tagman %v wrote to stderr: %q", args, stderr)
		}
		var o outcome
		if err := json.Unmarshal([]byte(stdout), &o); err != nil {
			t.Fatalf("tagman %v: %v\n%s", args, err, stdout)
		}
		return code, o
	}
	if code, o := decode("-json", "-check"); code != 1 || o.OK || len(o.Files) != 1 || o.Files[0].Status != "missing" {
		t.Errorf("-json -check = %d, %+v", code, o)
	}
	if code, o := decode("-inspect"); code != 0 || !o.OK || o.Version != 1 || len(o.Files) != 1 || o.Files[0].Status != "written" ||
		o.Files[0].File != filepath.Join(dir, "tagman_gen.go") || o.Program == nil || o.Program.Structs[0].Name != "A" {
		t.Errorf("-inspect = %d, %+v", code, o)
	}
	if code, o := decode("-json", "-check"); code != 0 || o.Files[0].Status != "up-to-date" || o.Program != nil {
		t.Errorf("-json -check after generating = %d, %+v", code, o)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package cli\n\ntype A struct {\n\tX int `validate:\"email\"`\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, o := decode("-json"); code != 1 || o.OK || len(o.Diagnostics) != 1 || o.Diagnostics[0].Code != "TM202" ||
		o.Diagnostics[0].Severity != "error" || o.Diagnostics[0].File != filepath.Join(dir, "a.go") || o.Diagnostics[0].Doc == "" {
		t.Errorf("-json with an error = %d, %+v", code, o)
	}
}
