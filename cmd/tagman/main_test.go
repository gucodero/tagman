package main

import (
	"bytes"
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
		{[]string{"-nope"}, 2, ""},
	} {
		code, stdout, _ := runCLI(tt.args...)
		if code != tt.code || !strings.Contains(stdout, tt.out) {
			t.Errorf("tagman %s = %d, %q; want %d with %q", strings.Join(tt.args, " "), code, stdout, tt.code, tt.out)
		}
	}
}
