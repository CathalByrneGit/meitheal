// Package pack loads and validates a package definition: the configuration that
// tells the table engine (package returns) what a particular return looks like.
// A package is a directory of JSON files:
//
//	manifest.json  name, version, measures, which columns repeat per measure,
//	               constraints, and the checks deliberately not made (with reasons)
//	headings.json  column headings -> canonical column codes (the vocab format)
//	entities.json  the known rows (e.g. the 31 planning authorities) and a total row
//
// Planning applications is the first package; others are added by writing a new
// directory, with no Go code.
package pack

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/CathalByrneGit/meitheal/vocab"
)

// Measure is a dimension that repeats a set of columns, such as received/refused.
type Measure struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"` // matched against the upper-cased heading text
	re      *regexp.Regexp
}

// Constraint is a declarative check on one row. Types:
//
//	nonNegative                       every value is >= 0
//	sumEquals    parts[], total       the parts add up to the total
//	lessOrEqual  a, b                 a <= b
//
// Operands are canonical keys, or "prefix.*" for every key under a prefix.
type Constraint struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Severity    string   `json:"severity"` // "error" or "warning"
	Parts       []string `json:"parts,omitempty"`
	Total       string   `json:"total,omitempty"`
	A           string   `json:"a,omitempty"`
	B           string   `json:"b,omitempty"`
	Description string   `json:"description,omitempty"`
}

// NotChecked records a check that was considered and left out, and why.
type NotChecked struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Manifest is manifest.json.
type Manifest struct {
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	Description  string       `json:"description"`
	Kind         string       `json:"kind"`
	Entities     string       `json:"entities"`
	Headings     string       `json:"headings"`
	EntityColumn string       `json:"entityColumn"`
	Measures     []Measure    `json:"measures"`
	Repeating    []string     `json:"repeating"`
	Constraints  []Constraint `json:"constraints"`
	NotChecked   []NotChecked `json:"notChecked"`
	Fuzzy        *Fuzzy       `json:"fuzzy,omitempty"`
}

// Fuzzy configures the fallback that maps a heading no rule matched to the most
// similar column by Jaro-Winkler similarity against each column's code,
// description and aliases. Defaults: on, threshold 0.92, margin 0.02. A fuzzy
// mapping is always reported so that a person confirms it.
type Fuzzy struct {
	Disabled  bool    `json:"disabled,omitempty"`
	Threshold float64 `json:"threshold,omitempty"` // minimum similarity to accept
	Margin    float64 `json:"margin,omitempty"`    // minimum lead over the next-best column
}

// Entity is a known row name with its accepted alternative spellings.
type Entity struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

type entitiesFile struct {
	Note     string   `json:"note"`
	Entities []Entity `json:"entities"`
	Total    *Entity  `json:"total"`
}

// Package is a loaded, validated package definition.
type Package struct {
	Manifest
	Headings *vocab.Vocabulary
	Entities []Entity
	Total    *Entity

	keys   []string
	byKey  map[string]match
	allKey []string
}

type match struct {
	name  string
	total bool
}

// Load reads and validates a package from fsys (an os.DirFS or an embed.FS root).
func Load(fsys fs.FS) (*Package, error) {
	read := func(name string) ([]byte, error) { return fs.ReadFile(fsys, name) }
	mb, err := read("manifest.json")
	if err != nil {
		return nil, err
	}
	p := &Package{}
	if err := json.Unmarshal(mb, &p.Manifest); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	if p.Name == "" || p.Version == "" {
		return nil, fmt.Errorf("manifest.json: name and version are required")
	}
	if p.Kind != "table-return" {
		return nil, fmt.Errorf("manifest.json: kind %q is not supported (want table-return)", p.Kind)
	}
	hb, err := read(p.Manifest.Headings)
	if err != nil {
		return nil, fmt.Errorf("headings: %w", err)
	}
	if p.Headings, err = vocab.Parse(hb); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Manifest.Headings, err)
	}
	eb, err := read(p.Manifest.Entities)
	if err != nil {
		return nil, fmt.Errorf("entities: %w", err)
	}
	var ef entitiesFile
	if err := json.Unmarshal(eb, &ef); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Manifest.Entities, err)
	}
	p.Entities, p.Total = ef.Entities, ef.Total
	if len(p.Entities) == 0 {
		return nil, fmt.Errorf("%s: no entities", p.Manifest.Entities)
	}

	codes := map[string]bool{}
	for _, c := range p.Headings.Codes {
		codes[c.Code] = true
	}
	if !codes[p.EntityColumn] {
		return nil, fmt.Errorf("entityColumn %q is not a code in %s", p.EntityColumn, p.Manifest.Headings)
	}
	if len(p.Measures) == 0 && len(p.Repeating) > 0 {
		return nil, fmt.Errorf("repeating columns need at least one measure")
	}
	for i := range p.Measures {
		m := &p.Measures[i]
		if m.Name == "" {
			return nil, fmt.Errorf("measure %d has no name", i)
		}
		if m.re, err = regexp.Compile(m.Pattern); err != nil {
			return nil, fmt.Errorf("measure %q: %w", m.Name, err)
		}
	}
	for _, c := range p.Repeating {
		if !codes[c] {
			return nil, fmt.Errorf("repeating column %q is not a code in %s", c, p.Manifest.Headings)
		}
	}
	if p.Fuzzy == nil {
		p.Fuzzy = &Fuzzy{}
	}
	if p.Fuzzy.Threshold == 0 {
		p.Fuzzy.Threshold = 0.92
	}
	if p.Fuzzy.Margin == 0 {
		p.Fuzzy.Margin = 0.02
	}
	if p.Fuzzy.Threshold <= 0 || p.Fuzzy.Threshold > 1 || p.Fuzzy.Margin < 0 || p.Fuzzy.Margin >= 1 {
		return nil, fmt.Errorf("fuzzy: threshold must be in (0,1] and margin in [0,1)")
	}
	p.buildKeys()
	if err := p.checkConstraints(); err != nil {
		return nil, err
	}
	p.buildEntityIndex()
	return p, nil
}

// IsRepeating reports whether a column code repeats per measure.
func (p *Package) IsRepeating(code string) bool {
	for _, c := range p.Repeating {
		if c == code {
			return true
		}
	}
	return false
}

// buildKeys lists canonical keys in heading order: "code", or "measure.code" for
// repeating columns.
func (p *Package) buildKeys() {
	for _, c := range p.Headings.Codes {
		switch {
		case c.Code == p.EntityColumn:
		case p.IsRepeating(c.Code):
			// emitted per measure below, to keep measures together
		default:
			p.keys = append(p.keys, c.Code)
		}
	}
	for _, m := range p.Measures {
		for _, c := range p.Headings.Codes {
			if p.IsRepeating(c.Code) {
				p.keys = append(p.keys, m.Name+"."+c.Code)
			}
		}
	}
}

// Keys returns every canonical value key a record of this package can hold.
func (p *Package) Keys() []string { return append([]string(nil), p.keys...) }

// Expand resolves a constraint operand: "prefix.*" to every key under the prefix,
// otherwise the key itself. It returns nil if nothing matches.
func (p *Package) Expand(operand string) []string {
	var out []string
	if prefix, ok := strings.CutSuffix(operand, ".*"); ok {
		for _, k := range p.keys {
			if strings.HasPrefix(k, prefix+".") {
				out = append(out, k)
			}
		}
		return out
	}
	for _, k := range p.keys {
		if k == operand {
			return []string{k}
		}
	}
	return nil
}

func (p *Package) checkConstraints() error {
	seen := map[string]bool{}
	need := func(id, operand string) error {
		if len(p.Expand(operand)) == 0 {
			return fmt.Errorf("constraint %q: %q matches no column", id, operand)
		}
		return nil
	}
	for _, c := range p.Constraints {
		if c.ID == "" || seen[c.ID] {
			return fmt.Errorf("constraint ids must be present and unique (%q)", c.ID)
		}
		seen[c.ID] = true
		if c.Severity != "error" && c.Severity != "warning" {
			return fmt.Errorf("constraint %q: severity must be error or warning", c.ID)
		}
		switch c.Type {
		case "nonNegative":
		case "sumEquals":
			if len(c.Parts) == 0 || c.Total == "" {
				return fmt.Errorf("constraint %q: sumEquals needs parts and total", c.ID)
			}
			for _, part := range c.Parts {
				if err := need(c.ID, part); err != nil {
					return err
				}
			}
			if len(p.Expand(c.Total)) != 1 {
				return fmt.Errorf("constraint %q: total %q must be exactly one column", c.ID, c.Total)
			}
		case "lessOrEqual":
			if len(p.Expand(c.A)) != 1 || len(p.Expand(c.B)) != 1 {
				return fmt.Errorf("constraint %q: a and b must each be exactly one column", c.ID)
			}
		default:
			return fmt.Errorf("constraint %q: unknown type %q", c.ID, c.Type)
		}
	}
	return nil
}

// ---- entities ----

var fadas = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u")

// NameKey is the comparison form of a name: letters and digits only, lower case,
// no fadas, so "Q1 2026" and "Q2 2026" stay different.
func NameKey(s string) string {
	var b strings.Builder
	for _, r := range fadas.Replace(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func (p *Package) buildEntityIndex() {
	p.byKey = map[string]match{}
	add := func(e Entity, total bool) {
		for _, n := range append([]string{e.Name}, e.Aliases...) {
			p.byKey[NameKey(n)] = match{e.Name, total}
		}
	}
	for _, e := range p.Entities {
		add(e, false)
	}
	if p.Total != nil {
		add(*p.Total, true)
	}
	for k := range p.byKey {
		p.allKey = append(p.allKey, k)
	}
	sort.Strings(p.allKey)
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Resolve maps text to a known entity: an exact match on the comparison form, then
// a unique prefix ("Carlow"; "Cork" is ambiguous and stays unresolved), then a
// unique best match within two edits for OCR slips. ok is false when nothing
// clearly matches.
func (p *Package) Resolve(raw string) (name string, total, ok bool) {
	k := NameKey(raw)
	if len(k) < 4 {
		return "", false, false
	}
	if m, hit := p.byKey[k]; hit {
		return m.name, m.total, true
	}
	var pre []match
	seen := map[string]bool{}
	for _, c := range p.allKey {
		if strings.HasPrefix(c, k) && !seen[p.byKey[c].name] {
			seen[p.byKey[c].name] = true
			pre = append(pre, p.byKey[c])
		}
	}
	if len(pre) == 1 {
		return pre[0].name, pre[0].total, true
	}
	best, bestD, tie := "", 3, false
	for _, c := range p.allKey {
		d := editDistance(k, c)
		switch {
		case d < bestD:
			best, bestD, tie = c, d, false
		case d == bestD && p.byKey[c].name != p.byKey[best].name:
			tie = true
		}
	}
	if bestD <= 2 && !tie {
		return p.byKey[best].name, p.byKey[best].total, true
	}
	return "", false, false
}

// Measure picks the measure for a repeating column from its heading text, or "" if
// the heading does not say.
func (p *Package) MeasureOf(headingUpper string) string {
	for _, m := range p.Measures {
		if m.re.MatchString(headingUpper) {
			return m.Name
		}
	}
	return ""
}

// ---- headings ----

// HeadingMatch is how a heading was mapped to a column.
type HeadingMatch struct {
	Code  string
	Rule  string  // the rule id, for an explicit match
	Fuzzy bool    // true if matched by similarity, not by a rule
	Score float64 // similarity, for a fuzzy match
}

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

func fuzzyKey(s string) string {
	return strings.TrimSpace(nonWord.ReplaceAllString(strings.ToLower(s), " "))
}

// MapHeading maps one heading to a column code. Explicit rules come first; if
// none matches and fuzzy matching is on, the most similar column wins, but only
// with a similarity of at least Threshold and a lead of at least Margin over the
// next-best different column. Words that name a measure ("rec", "refused") are
// ignored when comparing. ok is false when nothing clearly matches.
func (p *Package) MapHeading(text string) (m HeadingMatch, ok bool) {
	if r := p.Headings.Normalise(text); r.Mapped {
		return HeadingMatch{Code: r.Code, Rule: r.Rule}, true
	}
	if p.Fuzzy.Disabled {
		return m, false
	}
	up := strings.ToUpper(text)
	for _, ms := range p.Measures {
		up = ms.re.ReplaceAllString(up, " ")
	}
	key := fuzzyKey(up)
	letters := 0
	for _, r := range key {
		if r >= 'a' && r <= 'z' {
			letters++
		}
	}
	if letters < 3 {
		return m, false
	}
	type scored struct {
		code  string
		score float64
	}
	var all []scored
	for _, c := range p.Headings.Codes {
		best := 0.0
		for _, cand := range append([]string{c.Code, c.Description}, c.Aliases...) {
			if ck := fuzzyKey(cand); ck != "" {
				best = max(best, JaroWinkler(key, ck))
			}
		}
		all = append(all, scored{c.Code, best})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].score > all[j].score })
	if len(all) == 0 || all[0].score < p.Fuzzy.Threshold {
		return m, false
	}
	if len(all) > 1 && all[0].score-all[1].score < p.Fuzzy.Margin {
		return m, false
	}
	return HeadingMatch{Code: all[0].code, Fuzzy: true, Score: all[0].score}, true
}
