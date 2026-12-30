// Package drift measures how far authorities' labels have drifted from the
// canonical vocabularies, and writes the crosswalks that remove the drift.
package drift

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/CathalByrneGit/meitheal/npad"
	"github.com/CathalByrneGit/meitheal/vocab"
)

// WriteCounts saves counts as authority,raw_value,n.
func WriteCounts(path string, rows []npad.Count) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"authority", "raw_value", "n"})
	for _, r := range rows {
		w.Write([]string{r.Authority, r.Raw, strconv.Itoa(r.N)})
	}
	w.Flush()
	return w.Error()
}

// ReadCounts loads a file written by WriteCounts.
func ReadCounts(path string) ([]npad.Count, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	var rows []npad.Count
	for i := 0; ; i++ {
		rec, err := r.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		if i == 0 {
			continue
		}
		n, err := strconv.Atoi(rec[2])
		if err != nil {
			return nil, fmt.Errorf("%s: row %d: %w", path, i+1, err)
		}
		rows = append(rows, npad.Count{Authority: rec[0], Raw: rec[1], N: n})
	}
}

type entry struct {
	code, rule, key string
	records         int
	authorities     int
}

// Report is the drift analysis of one vocabulary.
type Report struct {
	Field        string
	RawExact     int
	RawKeys      int
	Codes        int
	Total        int
	Unmapped     []entry
	UnmappedRecs int
	ByCode       map[string]int
	Authorities  []authRow
	entries      []entry
}

type authRow struct {
	Name       string
	Raw, Canon int
}

// Analyse maps every raw value in counts and summarises the drift.
func Analyse(field string, counts []npad.Count) (*Report, error) {
	v, err := vocab.Load(field)
	if err != nil {
		return nil, err
	}
	type agg struct {
		n     int
		auths map[string]bool
	}
	byKey := map[string]*agg{}
	exact := map[string]bool{}
	perAuthRaw := map[string]map[string]bool{}
	for _, c := range counts {
		k := vocab.Key(c.Raw)
		a := byKey[k]
		if a == nil {
			a = &agg{auths: map[string]bool{}}
			byKey[k] = a
		}
		a.n += c.N
		a.auths[c.Authority] = true
		exact[c.Raw] = true
		if perAuthRaw[c.Authority] == nil {
			perAuthRaw[c.Authority] = map[string]bool{}
		}
		perAuthRaw[c.Authority][k] = true
	}
	rep := &Report{Field: field, RawExact: len(exact), RawKeys: len(byKey), ByCode: map[string]int{}}
	codeOf := map[string]string{}
	for k, a := range byKey {
		r := v.Normalise(k)
		code := r.Code
		if !r.Mapped {
			code = "UNMAPPED"
		}
		codeOf[k] = code
		e := entry{code, r.Rule, k, a.n, len(a.auths)}
		rep.entries = append(rep.entries, e)
		rep.Total += a.n
		rep.ByCode[code] += a.n
		if !r.Mapped {
			rep.Unmapped = append(rep.Unmapped, e)
			rep.UnmappedRecs += a.n
		}
	}
	for c := range rep.ByCode {
		if c != "UNMAPPED" {
			rep.Codes++
		}
	}
	sort.Slice(rep.entries, func(i, j int) bool {
		a, b := rep.entries[i], rep.entries[j]
		if a.code != b.code {
			return a.code < b.code
		}
		return a.records > b.records
	})
	sort.Slice(rep.Unmapped, func(i, j int) bool { return rep.Unmapped[i].records > rep.Unmapped[j].records })
	for name, keys := range perAuthRaw {
		cs := map[string]bool{}
		for k := range keys {
			cs[codeOf[k]] = true
		}
		rep.Authorities = append(rep.Authorities, authRow{name, len(keys), len(cs)})
	}
	sort.Slice(rep.Authorities, func(i, j int) bool {
		if rep.Authorities[i].Raw != rep.Authorities[j].Raw {
			return rep.Authorities[i].Raw > rep.Authorities[j].Raw
		}
		return rep.Authorities[i].Name < rep.Authorities[j].Name
	})
	return rep, nil
}

// WriteCrosswalk writes the raw -> canonical table for review.
func (r *Report) WriteCrosswalk(dir string) error {
	f, err := os.Create(filepath.Join(dir, r.Field+".csv"))
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"canonical", "rule", "normalised_raw_value", "records", "authorities"})
	for _, e := range r.entries {
		w.Write([]string{e.code, e.rule, e.key, strconv.Itoa(e.records), strconv.Itoa(e.authorities)})
	}
	w.Flush()
	return w.Error()
}

// Markdown renders the report section for this vocabulary.
func (r *Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s\n\n", r.Field)
	fmt.Fprintf(&b, "- Raw distinct values (exact strings): **%d**; after trimming/case: **%d**; canonical codes: **%d**\n", r.RawExact, r.RawKeys, r.Codes)
	fmt.Fprintf(&b, "- Records mapped by a rule: **%.1f%%** of %s (unmapped distinct values: %d)\n\n", 100*float64(r.Total-r.UnmappedRecs)/float64(r.Total), comma(r.Total), len(r.Unmapped))
	b.WriteString("| Canonical | Records |\n|---|---:|\n")
	type kv struct {
		k string
		v int
	}
	var codes []kv
	for k, v := range r.ByCode {
		codes = append(codes, kv{k, v})
	}
	sort.Slice(codes, func(i, j int) bool { return codes[i].v > codes[j].v })
	for _, c := range codes {
		fmt.Fprintf(&b, "| %s | %s |\n", c.k, comma(c.v))
	}
	b.WriteString("\nAuthorities using the most distinct raw values (trimmed/case-folded):\n\n| Authority | Distinct raw | Canonical |\n|---|---:|---:|\n")
	for i, a := range r.Authorities {
		if i == 8 {
			break
		}
		fmt.Fprintf(&b, "| %s | %d | %d |\n", a.Name, a.Raw, a.Canon)
	}
	if len(r.Unmapped) > 0 {
		b.WriteString("\nTop unmapped values (need human review):\n\n")
		for i, e := range r.Unmapped {
			if i == 10 {
				break
			}
			fmt.Fprintf(&b, "- `%s` (%s)\n", truncate(e.key, 70), comma(e.records))
		}
	}
	return b.String()
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func comma(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
