// meitheal is the command-line tool for the Irish planning schema: it
// normalises labels, measures drift, converts NPAD records to the canonical
// model, validates records, and emits the JSON Schema.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CathalByrneGit/meitheal/drift"
	"github.com/CathalByrneGit/meitheal/model"
	"github.com/CathalByrneGit/meitheal/npad"
	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
	"github.com/CathalByrneGit/meitheal/returns"
	"github.com/CathalByrneGit/meitheal/vocab"
	"github.com/CathalByrneGit/meitheal/web"
)

const usage = `meitheal - open schema for Irish planning applications

  meitheal schema [-ocrkit]               print the JSON Schema (-ocrkit: variant for ocrkit extract -schema)
  meitheal vocab [field]                  list vocabularies, or show one with its rules
  meitheal normalise <field> <value>...   map raw labels to canonical codes
  meitheal fetch [-dir data]              download label counts per authority from NPAD
  meitheal drift [-dir data] [-out .]     write crosswalks/ and REPORT.md from fetched counts
  meitheal sample [-n 100] [-offset 0]            download raw NPAD records (JSONL)
  meitheal convert [-in file]             raw NPAD JSONL (stdin) -> canonical JSONL (stdout)
  meitheal validate [-in file]            validate canonical JSONL (stdin); exit 1 on errors
  meitheal returns [-pkg dir] [-in t.xlsx] [-sheet name] [-period 2025]   a return table (Excel .xlsx, or CSV, e.g. from: ocrkit csv -what tables) -> JSONL;
                                            issues on stderr; exit 1 on errors. Default package: planning-returns
  meitheal serve [-addr 127.0.0.1:8080] [-pkg dir]... [-ocrkit path]   local web app (loopback only)
  meitheal package check <dir>            validate a package directory (manifest, headings, entities, constraints)
  meitheal package show [dir]             describe a package: columns, constraints, and checks deliberately not made
  meitheal package schema [dir]           JSON Schema of a package's records
`

func fail(err error) {
	fmt.Fprintln(os.Stderr, "meitheal:", err)
	os.Exit(1)
}

// version is the program version; set with -ldflags "-X main.version=...".
var version = "dev"

// multiFlag collects a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// loadPackage reads a package directory, or the built-in planning package for "".
func loadPackage(dir string) (*pack.Package, error) {
	if dir == "" {
		return packages.Planning()
	}
	return pack.Load(os.DirFS(dir))
}

func input(path string) (*os.File, error) {
	if path == "" || path == "-" {
		return os.Stdin, nil
	}
	return os.Open(path)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	ctx := context.Background()
	switch cmd {
	case "schema":
		fs := flag.NewFlagSet("schema", flag.ExitOnError)
		oc := fs.Bool("ocrkit", false, "omit extension keywords ocrkit's parser rejects")
		fs.Parse(args)
		build := model.JSONSchema
		if *oc {
			build = model.OCRKitSchema
		}
		b, err := build()
		if err != nil {
			fail(err)
		}
		fmt.Println(string(b))

	case "vocab":
		if len(args) == 0 {
			for _, f := range vocab.Fields() {
				v, _ := vocab.Load(f)
				fmt.Printf("%-18s %2d codes, %2d rules  %s\n", f, len(v.Codes), len(v.Rules), v.Description)
			}
			return
		}
		v, err := vocab.Load(args[0])
		if err != nil {
			fail(err)
		}
		b, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(b))

	case "normalise":
		if len(args) < 2 {
			fail(fmt.Errorf("usage: normalise <field> <value>..."))
		}
		v, err := vocab.Load(args[0])
		if err != nil {
			fail(err)
		}
		for _, raw := range args[1:] {
			r := v.Normalise(raw)
			if !r.Mapped {
				fmt.Printf("%q\tUNMAPPED\n", raw)
				continue
			}
			fmt.Printf("%q\t%s\t(rule %s)\n", raw, r.Code, r.Rule)
		}

	case "fetch":
		fs := flag.NewFlagSet("fetch", flag.ExitOnError)
		dir := fs.String("dir", "data", "output directory")
		fs.Parse(args)
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			fail(err)
		}
		for _, f := range npad.VocabFields {
			rows, err := npad.FetchCounts(ctx, f)
			if err != nil {
				fail(err)
			}
			if err := drift.WriteCounts(filepath.Join(*dir, "raw_"+f+".csv"), rows); err != nil {
				fail(err)
			}
			fmt.Fprintf(os.Stderr, "%s: %d rows\n", f, len(rows))
		}

	case "drift":
		fs := flag.NewFlagSet("drift", flag.ExitOnError)
		dir := fs.String("dir", "data", "directory written by fetch")
		out := fs.String("out", ".", "project directory to write crosswalks/ and REPORT.md into")
		fs.Parse(args)
		xw := filepath.Join(*out, "crosswalks")
		if err := os.MkdirAll(xw, 0o755); err != nil {
			fail(err)
		}
		var md strings.Builder
		md.WriteString("# Vocabulary drift report\n\nSource: NPAD (data.gov.ie, CC-BY 4.0). Generated by `meitheal drift`.\n")
		for _, f := range vocab.Fields() {
			rows, err := drift.ReadCounts(filepath.Join(*dir, "raw_"+f+".csv"))
			if err != nil {
				fmt.Fprintf(os.Stderr, "skipping %s: %v\n", f, err)
				continue
			}
			rep, err := drift.Analyse(f, rows)
			if err != nil {
				fail(err)
			}
			if err := rep.WriteCrosswalk(xw); err != nil {
				fail(err)
			}
			md.WriteString(rep.Markdown())
		}
		if err := os.WriteFile(filepath.Join(*out, "REPORT.md"), []byte(md.String()), 0o644); err != nil {
			fail(err)
		}
		fmt.Fprintln(os.Stderr, "wrote", filepath.Join(*out, "REPORT.md"), "and", xw)

	case "sample":
		fs := flag.NewFlagSet("sample", flag.ExitOnError)
		n := fs.Int("n", 100, "records")
		off := fs.Int("offset", 0, "skip this many records (NPAD is ordered by OBJECTID, grouped by authority)")
		fs.Parse(args)
		recs, err := npad.FetchSample(ctx, *n, *off)
		if err != nil {
			fail(err)
		}
		enc := json.NewEncoder(os.Stdout)
		for _, r := range recs {
			enc.Encode(r)
		}

	case "returns":
		fs := flag.NewFlagSet("returns", flag.ExitOnError)
		in := fs.String("in", "-", "table as Excel .xlsx or CSV (default stdin)")
		sheet := fs.String("sheet", "", "worksheet to read, by name or number (default: the only one with a table)")
		period := fs.String("period", "", "period to record, e.g. 2025")
		dir := fs.String("pkg", "", "package directory (default: the built-in planning-returns package)")
		fs.Parse(args)
		pkg, err := loadPackage(*dir)
		if err != nil {
			fail(err)
		}
		f, err := input(*in)
		if err != nil {
			fail(err)
		}
		defer f.Close()
		rows, notes, err := readTable(f, pkg, *sheet)
		if err != nil {
			fail(err)
		}
		for _, n := range notes {
			fmt.Fprintln(os.Stderr, "note: "+n)
		}
		res, err := returns.Parse(pkg, rows, returns.Options{Period: *period, Source: *in})
		if err != nil {
			fail(err)
		}
		enc := json.NewEncoder(os.Stdout)
		for _, r := range res.Records {
			enc.Encode(r)
		}
		warns := 0
		for _, is := range res.Issues {
			fmt.Fprintf(os.Stderr, "%s: %s: %s\n", is.Severity, is.Field, is.Message)
			if is.Severity == model.Warning {
				warns++
			}
		}
		fmt.Fprintf(os.Stderr, "%d records, %d errors, %d warnings\n", len(res.Records), res.Errors(), warns)
		if res.Errors() > 0 {
			os.Exit(1)
		}

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("addr", "127.0.0.1:8080", "address to listen on (loopback only)")
		ocr := fs.String("ocrkit", "", "path to the ocrkit binary (default: ocrkit on PATH, if any)")
		var dirs multiFlag
		fs.Var(&dirs, "pkg", "package directory to offer besides the built-in one (repeatable)")
		fs.Parse(args)
		builtin, err := packages.Planning()
		if err != nil {
			fail(err)
		}
		cfg := web.Config{Addr: *addr, Packages: []*pack.Package{builtin}, OCRKit: *ocr, Version: version}
		for _, d := range dirs {
			p, err := loadPackage(d)
			if err != nil {
				fail(fmt.Errorf("-pkg %s: %w", d, err))
			}
			cfg.Packages = append(cfg.Packages, p)
		}
		if cfg.OCRKit == "" {
			cfg.OCRKit, _ = exec.LookPath("ocrkit")
		}
		if err := web.Serve(ctx, cfg); err != nil {
			fail(err)
		}
	case "package":
		if len(args) == 0 {
			fail(fmt.Errorf("usage: package check <dir> | show [dir] | schema [dir]"))
		}
		sub, rest := args[0], args[1:]
		dir := ""
		if len(rest) > 0 {
			dir = rest[0]
		}
		if sub == "check" && dir == "" {
			fail(fmt.Errorf("usage: package check <dir>"))
		}
		pkg, err := loadPackage(dir)
		if err != nil {
			fail(err)
		}
		switch sub {
		case "check":
			fmt.Printf("ok: %s %s: %d columns, %d entities, %d constraints\n", pkg.Name, pkg.Version, len(pkg.Keys()), len(pkg.Entities), len(pkg.Constraints))
		case "show":
			fmt.Printf("%s %s\n%s\n\ncolumns (%d):\n", pkg.Name, pkg.Version, pkg.Description, len(pkg.Keys()))
			for _, k := range pkg.Keys() {
				fmt.Println("  " + k)
			}
			fmt.Printf("\nconstraints:\n")
			for _, c := range pkg.Constraints {
				fmt.Printf("  %-22s %-8s %-12s %s\n", c.ID, c.Severity, c.Type, c.Description)
			}
			fmt.Printf("\nchecks deliberately not made:\n")
			for _, n := range pkg.NotChecked {
				fmt.Printf("  %s: %s\n", n.ID, n.Reason)
			}
		case "schema":
			b, err := returns.Schema(pkg)
			if err != nil {
				fail(err)
			}
			fmt.Println(string(b))
		default:
			fail(fmt.Errorf("unknown package command %q", sub))
		}

	case "convert", "validate":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		in := fs.String("in", "-", "input JSONL file (default stdin)")
		fs.Parse(args)
		f, err := input(*in)
		if err != nil {
			fail(err)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		enc := json.NewEncoder(os.Stdout)
		var n, errs, warns, bad int
		for line := 1; sc.Scan(); line++ {
			if len(strings.TrimSpace(sc.Text())) == 0 {
				continue
			}
			var app model.Application
			if cmd == "convert" {
				var raw map[string]any
				if err := json.Unmarshal(sc.Bytes(), &raw); err != nil {
					fail(fmt.Errorf("line %d: %w", line, err))
				}
				if app, err = npad.Convert(raw); err != nil {
					fail(err)
				}
				enc.Encode(app)
			} else {
				dec := json.NewDecoder(strings.NewReader(sc.Text()))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&app); err != nil {
					fmt.Printf("line %d: error: not a valid record: %v\n", line, err)
					errs++
					n++
					bad++
					continue
				}
			}
			n++
			issues := app.Validate()
			e := 0
			for _, is := range issues {
				if is.Severity == model.Error {
					errs++
					e++
				} else {
					warns++
				}
				if cmd == "validate" {
					fmt.Printf("line %d %s: %s %s: %s\n", line, app.ApplicationID, is.Severity, is.Field, is.Message)
				}
			}
			if e > 0 {
				bad++
			}
		}
		if err := sc.Err(); err != nil {
			fail(err)
		}
		fmt.Fprintf(os.Stderr, "%d records, %d with errors (%d errors, %d warnings)\n", n, bad, errs, warns)
		if cmd == "validate" && errs > 0 {
			os.Exit(1)
		}

	default:
		fmt.Print(usage)
		os.Exit(2)
	}
}
