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
//	-explain  print what a diagnostic code means, such as TM201, and exit
//	-tags     extra build tags, separated by commas
//
// Problems are reported compiler-style, with a code such as TM201 that the
// README of tagman documents. The exit status is 0 on success, 1 when there
// are problems or -check fails, and 2 for wrong usage.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gucodero/tagman/internal/diag"
	"github.com/gucodero/tagman/internal/generator"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tagman", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "write nothing; exit 1 if a generated file is missing, out of date or no longer generated")
	dryRun := fs.Bool("dry-run", false, "print the generated files instead of writing them")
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
		info, ok := diag.Explain(diag.Code(strings.ToUpper(*explain)))
		switch {
		case strings.EqualFold(*explain, "all"):
			for _, i := range diag.Codes() {
				fmt.Fprintf(stdout, "%s  %s\n", i.Code, i.Title)
			}
			return 0
		case !ok:
			fmt.Fprintf(stderr, "tagman: unknown code %s; tagman -explain all lists them\n", *explain)
			return 2
		}
		fmt.Fprintf(stdout, "%s (%s): %s\n%s\n", info.Code, info.Severity, info.Title, diag.DocURL)
		return 0
	}
	if *check && *dryRun {
		fmt.Fprintln(stderr, "tagman: -check and -dry-run cannot be used together")
		return 2
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "tagman:", err)
		return 1
	}
	cfg := generator.Config{Dir: cwd, Patterns: fs.Args()}
	if *tags != "" {
		cfg.Tags = strings.Split(*tags, ",")
	}
	res, err := generator.Run(cfg)
	if err != nil {
		if diags, ok := generator.AsDiagnostics(err); ok {
			fmt.Fprintln(stderr, diags.Format(cwd))
		} else {
			fmt.Fprintln(stderr, strings.TrimPrefix(err.Error(), "tagman: "))
		}
		return 1
	}
	if len(res.Warnings) > 0 {
		fmt.Fprintln(stderr, res.Warnings.Format(cwd))
	}
	rel := func(p string) string {
		if r, err := filepath.Rel(cwd, p); err == nil {
			return r
		}
		return p
	}
	switch {
	case *dryRun:
		for _, f := range res.Files {
			if f.Source != nil {
				fmt.Fprintf(stdout, "// tagman: %s\n\n", rel(f.Path))
				_, _ = stdout.Write(f.Source)
				fmt.Fprintln(stdout)
			}
		}
	case *check:
		status := 0
		for _, f := range res.Files {
			current, err := os.ReadFile(f.Path)
			switch {
			case f.Source == nil && err == nil:
				fmt.Fprintf(stderr, "tagman: %s is no longer generated; run go generate to remove it\n", rel(f.Path))
				status = 1
			case f.Source == nil:
			case errors.Is(err, iofs.ErrNotExist):
				fmt.Fprintf(stderr, "tagman: %s does not exist; run go generate\n", rel(f.Path))
				status = 1
			case err != nil:
				fmt.Fprintln(stderr, "tagman:", err)
				status = 1
			case !bytes.Equal(current, f.Source):
				fmt.Fprintf(stderr, "tagman: %s is out of date; run go generate\n", rel(f.Path))
				status = 1
			}
		}
		return status
	default:
		if err := res.Write(); err != nil {
			fmt.Fprintln(stderr, "tagman:", err)
			return 1
		}
		for _, f := range res.Files {
			if f.Source == nil {
				fmt.Fprintf(stderr, "tagman: removed %s, which has no types to validate now\n", rel(f.Path))
			} else {
				fmt.Fprintf(stderr, "tagman: wrote %s (%d types)\n", rel(f.Path), f.Types)
			}
		}
	}
	return 0
}
