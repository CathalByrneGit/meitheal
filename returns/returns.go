// Package returns is the table engine: it reads a return (rows of cells from an
// Excel export, or from a table recovered by OCR with `ocrkit csv -what tables`)
// for any package definition (package pack). It maps headings to canonical
// columns, resolves row names to known entities, reads numbers conservatively,
// evaluates the package's declarative constraints, and says exactly which cells
// to review. Nothing here is specific to planning.
package returns

import (
	"fmt"
	"strings"

	"github.com/CathalByrneGit/meitheal/model"
	"github.com/CathalByrneGit/meitheal/pack"
)

// Options for Parse.
type Options struct {
	Period string // e.g. "2025", copied to every record
	Source string // e.g. the file name
	// Pin maps a column index of the header row to a column code, overriding the
	// heading mapping. A pinned heading counts as confirmed by a person.
	Pin map[int]string
}

// Record is one row of a return: one entity (e.g. a planning authority) for a
// period. Values holds only numbers that were read; a missing key means the
// source had no readable number there.
type Record struct {
	Package  string         `json:"package"`
	Entity   string         `json:"entity"`
	EntityID string         `json:"entity_id"`
	Period   string         `json:"period,omitempty"`
	Total    bool           `json:"total,omitempty"` // the total row, not an entity
	Values   map[string]int `json:"values"`
	Source   string         `json:"source,omitempty"`
}

// Result of parsing one table.
type Result struct {
	Records  []Record
	Issues   []model.Issue
	Columns  []string        // canonical key per column of the header row, "" if unmapped
	Header   int             // index of the header row
	Headings []HeadingResult // how each header cell was mapped
	Rows     []RowResult     // every input row below the header, with per-cell results
}

// Errors counts issues of severity error.
func (r *Result) Errors() int {
	n := 0
	for _, i := range r.Issues {
		if i.Severity == model.Error {
			n++
		}
	}
	return n
}

var tidy = strings.NewReplacer("_", " ", ".", " ", "|", " ", "\n", " ")

type colSpec struct{ code, measure string }

func (c colSpec) key() string {
	switch {
	case c.code == "":
		return ""
	case c.measure != "":
		return c.measure + "." + c.code
	}
	return c.code
}

// readHeader maps one row to column specs and returns how many cells matched.
// A repeating column takes its measure from the heading text, or else from its
// order of appearance (first occurrence: first measure, second: second).
func readHeader(p *pack.Package, row []string, pin map[int]string) ([]colSpec, int, []model.Issue, []HeadingResult) {
	var notes []model.Issue
	specs := make([]colSpec, len(row))
	heads := make([]HeadingResult, len(row))
	for i, cell := range row {
		heads[i] = HeadingResult{Index: i, Raw: cell}
	}
	seen := map[string]int{}
	matched := 0
	for i, cell := range row {
		text := strings.ToUpper(strings.Join(strings.Fields(tidy.Replace(cell)), " "))
		hm, ok := p.MapHeading(text)
		if code, pinned := pin[i]; pinned {
			hm, ok = pack.HeadingMatch{Code: code}, true
			heads[i].Pinned = true
		}
		if !ok {
			continue
		}
		matched++
		specs[i].code = hm.Code
		heads[i].Mapped, heads[i].Code, heads[i].Fuzzy, heads[i].Score = true, hm.Code, hm.Fuzzy, hm.Score
		if hm.Fuzzy {
			notes = append(notes, model.Issue{Severity: model.Warning, Field: "header",
				Message: fmt.Sprintf("heading %q mapped to %q by similarity (%.2f); please confirm", strings.TrimSpace(cell), hm.Code, hm.Score)})
		}
		if !p.IsRepeating(hm.Code) {
			continue
		}
		m := p.MeasureOf(text)
		if m == "" {
			n := seen[hm.Code]
			if n >= len(p.Measures) {
				n = len(p.Measures) - 1
			}
			m = p.Measures[n].Name
		}
		specs[i].measure = m
		seen[hm.Code]++
	}
	for i := range specs {
		heads[i].Key = specs[i].key()
	}
	return specs, matched, notes, heads
}

// Parse reads rows (header row first, possibly after a few title rows).
func Parse(p *pack.Package, rows [][]string, opt Options) (*Result, error) {
	res := &Result{Header: -1}
	known := map[string]bool{}
	for _, c := range p.Headings.Codes {
		known[c.Code] = true
	}
	for _, code := range opt.Pin {
		if !known[code] {
			return nil, fmt.Errorf("pin: unknown column %q", code)
		}
	}
	var specs []colSpec
	for i := 0; i < len(rows) && i < 12; i++ {
		s, n, notes, heads := readHeader(p, rows[i], opt.Pin)
		if n >= 3 {
			for col := range opt.Pin {
				if col < 0 || col >= len(s) {
					return nil, fmt.Errorf("pin: column %d out of range (the header row has %d columns)", col, len(s))
				}
			}
			specs, res.Header, res.Headings = s, i, heads
			res.Issues = append(res.Issues, notes...)
			break
		}
	}
	if res.Header < 0 {
		return nil, fmt.Errorf("no header row found: expected at least 3 recognisable column headings in the first 12 rows")
	}
	entityCol := 0
	for i, s := range specs {
		res.Columns = append(res.Columns, s.key())
		if s.code == p.EntityColumn {
			entityCol = i
		}
	}

	for ri := res.Header + 1; ri < len(rows); ri++ {
		row := rows[ri]
		if entityCol >= len(row) || blankRow(row) {
			continue
		}
		rr := RowResult{Index: ri, Label: row[entityCol], Cells: make([]CellResult, len(row))}
		parsed := map[string]Cell{}
		for ci, raw := range row {
			rr.Cells[ci].Raw = raw
			if ci >= len(specs) || specs[ci].code == "" || specs[ci].code == p.EntityColumn {
				continue
			}
			c := ParseCount(raw)
			parsed[specs[ci].key()] = c
			rr.Cells[ci].Key, rr.Cells[ci].Status, rr.Cells[ci].Value, rr.Cells[ci].Note = specs[ci].key(), cellStatus(c.Status), c.Value, c.Note
		}
		name, total, ok := p.Resolve(row[entityCol])
		if !ok {
			if hasNumbers(row, entityCol) {
				res.Issues = append(res.Issues, model.Issue{Severity: model.Warning, Field: fmt.Sprintf("row %d", ri+1),
					Message: fmt.Sprintf("row not recognised as a known %s: %q", p.EntityColumn, row[entityCol])})
			}
			res.Rows = append(res.Rows, rr)
			continue
		}
		rr.Recognised, rr.Entity, rr.EntityID, rr.Total = true, name, model.Slug(name), total
		rec := Record{Package: p.Name, Entity: name, EntityID: rr.EntityID, Period: opt.Period, Source: opt.Source, Total: total, Values: map[string]int{}}
		issues, inferred := fill(p, &rec, parsed)
		for ci := range rr.Cells {
			if k := rr.Cells[ci].Key; k != "" && inferred[k] {
				v := rec.Values[k]
				rr.Cells[ci].Status, rr.Cells[ci].Value = CellInferred, &v
				rr.Cells[ci].Note = fmt.Sprintf("unreadable (%q); inferred %d from the arithmetic", rr.Cells[ci].Raw, v)
			}
		}
		res.Issues = append(res.Issues, issues...)
		res.Issues = append(res.Issues, Validate(p, &rec)...)
		res.Records = append(res.Records, rec)
		res.Rows = append(res.Rows, rr)
	}
	return res, nil
}

func blankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func hasNumbers(row []string, skip int) bool {
	for i, c := range row {
		if i != skip && ParseCount(c).Value != nil {
			return true
		}
	}
	return false
}

// fill copies readable cells into the record, recovers one unreadable cell per
// sumEquals constraint from the arithmetic, and reports every repaired,
// unreadable or inferred cell.
func fill(p *pack.Package, rec *Record, cells map[string]Cell) ([]model.Issue, map[string]bool) {
	var out []model.Issue
	add := func(s model.Severity, key, msg string) {
		out = append(out, model.Issue{Severity: s, Field: rec.EntityID + "/" + key, Message: msg})
	}
	for key, c := range cells {
		if c.Value != nil {
			rec.Values[key] = *c.Value
		}
		if c.Status == Repaired {
			add(model.Warning, key, c.Note+"; please check")
		}
	}
	inferred := map[string]bool{}
	for _, c := range p.Constraints {
		if c.Type != "sumEquals" {
			continue
		}
		var parts []string
		for _, part := range c.Parts {
			parts = append(parts, p.Expand(part)...)
		}
		total := p.Expand(c.Total)[0]
		var bad []string
		for _, k := range parts {
			if cell, ok := cells[k]; ok && cell.Status == Unreadable {
				bad = append(bad, k)
			}
		}
		_, haveTotal := rec.Values[total]
		switch {
		case len(bad) == 1 && haveTotal:
			sum, missing := 0, []string{}
			for _, k := range parts {
				if v, ok := rec.Values[k]; ok {
					sum += v
				} else {
					missing = append(missing, k)
				}
			}
			if v := rec.Values[total] - sum; len(missing) == 1 && missing[0] == bad[0] && v >= 0 {
				rec.Values[bad[0]] = v
				inferred[bad[0]] = true
				add(model.Warning, bad[0], fmt.Sprintf("unreadable (%q); inferred %d from %s; please check", cells[bad[0]].Raw, v, total))
			}
		case len(bad) == 0 && !haveTotal && cells[total].Status == Unreadable:
			sum, complete := 0, true
			for _, k := range parts {
				v, ok := rec.Values[k]
				if !ok {
					complete = false
					break
				}
				sum += v
			}
			if complete {
				rec.Values[total] = sum
				inferred[total] = true
				add(model.Warning, total, fmt.Sprintf("unreadable (%q); inferred %d from the parts; please check", cells[total].Raw, sum))
			}
		}
	}
	for key, c := range cells {
		if c.Status == Unreadable && !inferred[key] {
			add(model.Error, key, fmt.Sprintf("cannot read %q as a number", c.Raw))
		}
	}
	return out, inferred
}

// Validate evaluates the package's constraints on one record. Each constraint
// states its own severity. A constraint is only evaluated when every value it
// needs is present: a missing value is not a zero.
func Validate(p *pack.Package, rec *Record) []model.Issue {
	var out []model.Issue
	sev := func(c pack.Constraint) model.Severity {
		if c.Severity == "warning" {
			return model.Warning
		}
		return model.Error
	}
	add := func(c pack.Constraint, key, format string, args ...any) {
		out = append(out, model.Issue{Severity: sev(c), Field: rec.EntityID + "/" + key, Message: fmt.Sprintf(format, args...) + " [" + c.ID + "]"})
	}
	for _, c := range p.Constraints {
		switch c.Type {
		case "nonNegative":
			for _, k := range p.Keys() {
				if v, ok := rec.Values[k]; ok && v < 0 {
					add(c, k, "must not be negative (%d)", v)
				}
			}
		case "sumEquals":
			var parts []string
			for _, part := range c.Parts {
				parts = append(parts, p.Expand(part)...)
			}
			total := p.Expand(c.Total)[0]
			sum, all := 0, true
			for _, k := range parts {
				v, ok := rec.Values[k]
				if !ok {
					all = false
					break
				}
				sum += v
			}
			if t, ok := rec.Values[total]; ok && all && sum != t {
				add(c, total, "%s add up to %d but %s is %d", strings.Join(c.Parts, "+"), sum, total, t)
			}
		case "lessOrEqual":
			a, b := p.Expand(c.A)[0], p.Expand(c.B)[0]
			va, oka := rec.Values[a]
			vb, okb := rec.Values[b]
			if oka && okb && va > vb {
				add(c, a, "%s (%d) exceeds %s (%d)", a, va, b, vb)
			}
		}
	}
	return out
}
