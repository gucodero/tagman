// Command tagman generates, in each package, a tagman_gen.go with a method
// Validate for each struct type with validate tags. Use it from go:generate:
//
//	//go:generate go run github.com/gucodero/tagman/cmd/tagman ./...
//
// Usage:
//
//	tagman [flags] [packages]
//
// The flags are:
//
//	-check    write nothing; exit with status 1 if a tagman_gen.go is
//	          missing, out of date, or no longer generated (for CI)
//	-dry-run  print the generated files instead of writing them
//	-json     print the outcome as JSON on stdout instead of text on stderr
//	-inspect  like -json, and also describe the generated methods: the rules
//	          of each field
//	-explain  print what a diagnostic code means, such as TM201, and exit
//	-tags     extra build tags, separated by commas
//
// Problems are reported compiler-style, with a code such as TM201 that the
// README of tagman documents. The exit status is 0 on success, 1 when there
// are problems or -check fails, and 2 for wrong usage. The package
// github.com/gucodero/tagman/gen runs tagman as a library.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gucodero/tagman/gen"
	"github.com/gucodero/tagman/internal/diag"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tagman", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "write nothing; exit 1 if a generated file is missing, out of date or no longer generated")
	dryRun := fs.Bool("dry-run", false, "print the generated files instead of writing them")
	asJSON := fs.Bool("json", false, "print the outcome as JSON on stdout instead of text on stderr")
	inspect := fs.Bool("inspect", false, "like -json, and also describe the generated methods")
	tags := fs.String("tags", "", "extra build tags, separated by commas")
	explain := fs.String("explain", "", "print what a diagnostic code means, such as TM201, and exit")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: tagman [flags] [packages]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *explain != "" {
		return explainCode(*explain, stdout, stderr)
	}
	*asJSON = *asJSON || *inspect
	switch {
	case *check && *dryRun:
		fmt.Fprintln(stderr, "tagman: -check and -dry-run cannot be used together")
		return 2
	case *asJSON && *dryRun:
		fmt.Fprintln(stderr, "tagman: -json and -inspect cannot be used with -dry-run: they all write to stdout")
		return 2
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "tagman:", err)
		return 1
	}
	cfg := gen.Config{Dir: cwd, Patterns: fs.Args()}
	for t := range strings.SplitSeq(*tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			cfg.Tags = append(cfg.Tags, t)
		}
	}
	o := generate(cfg, *dryRun, *check, stdout)
	if !*inspect {
		o.program = nil
	}
	if *asJSON {
		o.writeJSON(stdout)
	} else {
		o.writeText(stderr, cwd)
	}
	return o.status
}

// outcome is what a run did, written as text or as JSON.
type outcome struct {
	status  int // exit status
	diags   gen.Diagnostics
	err     string // a failure that is not a diagnostic, without "tagman: "
	files   []fileOutcome
	program *gen.Program
}

type fileOutcome struct {
	path   string
	status string
	types  int
}

// The statuses of a file: what was done with it, or with -check what is
// wrong with it.
const (
	statusWritten  = "written"
	statusRemoved  = "removed"
	statusPrinted  = "printed" // -dry-run
	statusUpToDate = "up-to-date"
)

func generate(cfg gen.Config, dryRun, check bool, stdout io.Writer) *outcome {
	o := &outcome{status: 1}
	res, err := gen.Run(context.Background(), cfg)
	if err != nil {
		o.err = strings.TrimPrefix(err.Error(), "tagman: ")
		return o
	}
	o.diags = res.Diagnostics
	if !res.OK() {
		return o
	}
	o.program = res.Program
	switch {
	case dryRun:
		for _, f := range res.Files {
			if f.Source != nil {
				fmt.Fprintf(stdout, "// tagman: %s\n\n", f.Path)
				_, _ = stdout.Write(f.Source)
				fmt.Fprintln(stdout)
				o.files = append(o.files, fileOutcome{f.Path, statusPrinted, f.Types})
			}
		}
	case check:
		statuses, err := res.Check()
		if err != nil {
			o.err = err.Error()
			return o
		}
		bad := make(map[string]string)
		for _, st := range statuses {
			bad[st.Path] = string(st.Status)
		}
		for _, f := range res.Files {
			if st, ok := bad[f.Path]; ok {
				o.files = append(o.files, fileOutcome{f.Path, st, f.Types})
			} else if f.Source != nil {
				o.files = append(o.files, fileOutcome{f.Path, statusUpToDate, f.Types})
			}
		}
		if len(statuses) > 0 {
			return o
		}
	default:
		if err := res.Write(); err != nil {
			o.err = err.Error()
			return o
		}
		for _, f := range res.Files {
			if f.Source == nil {
				o.files = append(o.files, fileOutcome{f.Path, statusRemoved, 0})
			} else {
				o.files = append(o.files, fileOutcome{f.Path, statusWritten, f.Types})
			}
		}
	}
	o.status = 0
	return o
}

// writeText writes the outcome for people, with paths relative to dir.
func (o *outcome) writeText(w io.Writer, dir string) {
	if len(o.diags) > 0 {
		fmt.Fprintln(w, o.diags.Format(dir))
	}
	if o.err != "" {
		fmt.Fprintln(w, "tagman:", o.err)
	}
	for _, f := range o.files {
		rel := f.path
		if r, err := filepath.Rel(dir, f.path); err == nil {
			rel = r
		}
		switch f.status {
		case statusWritten:
			fmt.Fprintf(w, "tagman: wrote %s (%d types)\n", rel, f.types)
		case statusRemoved:
			fmt.Fprintf(w, "tagman: removed %s, which has no types to validate now\n", rel)
		case string(gen.Stale):
			fmt.Fprintf(w, "tagman: %s is no longer generated; run go generate to remove it\n", rel)
		case string(gen.Missing):
			fmt.Fprintf(w, "tagman: %s does not exist; run go generate\n", rel)
		case string(gen.OutOfDate):
			fmt.Fprintf(w, "tagman: %s is out of date; run go generate\n", rel)
		}
	}
}

// jsonVersion is the version of the JSON format: a change that could break
// a reader increments it.
const jsonVersion = 1

type jsonOutcome struct {
	Version     int             `json:"version"`
	OK          bool            `json:"ok"`
	Error       string          `json:"error,omitempty"`
	Diagnostics gen.Diagnostics `json:"diagnostics"`
	Files       []jsonFile      `json:"files"`
	// Program is there with -inspect, when generation succeeds.
	Program *gen.Program `json:"program,omitempty"`
}

type jsonFile struct {
	File   string `json:"file"`
	Status string `json:"status"`
	Types  int    `json:"types"`
}

// writeJSON writes the outcome for programs, with absolute paths.
func (o *outcome) writeJSON(w io.Writer) {
	j := jsonOutcome{Version: jsonVersion, OK: o.status == 0, Error: o.err, Diagnostics: o.diags, Files: []jsonFile{}, Program: o.program}
	if j.Diagnostics == nil {
		j.Diagnostics = gen.Diagnostics{}
	}
	for _, f := range o.files {
		j.Files = append(j.Files, jsonFile{File: f.path, Status: f.status, Types: f.types})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(j)
}

// explainCode implements -explain.
func explainCode(code string, stdout, stderr io.Writer) int {
	if strings.EqualFold(code, "all") {
		for _, i := range diag.Codes() {
			fmt.Fprintf(stdout, "%s  %s\n", i.Code, i.Title)
		}
		return 0
	}
	info, ok := diag.Explain(diag.Code(strings.ToUpper(code)))
	if !ok {
		fmt.Fprintf(stderr, "tagman: unknown code %s; tagman -explain all lists them\n", code)
		return 2
	}
	fmt.Fprintf(stdout, "%s (%s): %s\n%s\n", info.Code, info.Severity, info.Title, diag.DocURL)
	return 0
}
