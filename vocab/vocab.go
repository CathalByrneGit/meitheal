// Package vocab holds the controlled vocabularies of the Irish planning schema
// and maps the raw labels authorities use onto canonical codes.
//
// Each vocabulary is a JSON file (data/*.json): the canonical codes with their
// meaning, and an ordered list of regular-expression rules. The first rule that
// matches the normalised raw value wins. Values no rule matches are reported as
// unmapped; they are never guessed.
package vocab

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed data/*.json
var files embed.FS

// Code is one canonical value and what it means.
type Code struct {
	Code        string   `json:"code"`
	Description string   `json:"description"`
	Aliases     []string `json:"aliases,omitempty"` // other wordings, used by fuzzy matching
}

// Rule maps raw values matching Pattern (RE2, applied to Key(raw)) to Code.
type Rule struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern"`
	Code    string `json:"code"`
	re      *regexp.Regexp
}

// Vocabulary is one controlled field.
type Vocabulary struct {
	Field       string `json:"field"`
	Description string `json:"description"`
	Codes       []Code `json:"codes"`
	Rules       []Rule `json:"rules"`
}

// Result is the outcome of mapping one raw value.
type Result struct {
	Code   string // canonical code; "" when unmapped
	Rule   string // id of the rule that matched
	Mapped bool
}

// None is the code for blank / N/A values. Records leave the field empty for it.
const None = "NONE"

var (
	once  sync.Once
	all   map[string]*Vocabulary
	names []string
	err   error
)

func load() {
	all = map[string]*Vocabulary{}
	entries, e := files.ReadDir("data")
	if e != nil {
		err = e
		return
	}
	for _, ent := range entries {
		b, e := files.ReadFile("data/" + ent.Name())
		if e != nil {
			err = e
			return
		}
		v, e := Parse(b)
		if e != nil {
			err = fmt.Errorf("%s: %w", ent.Name(), e)
			return
		}
		all[v.Field] = v
		names = append(names, v.Field)
	}
	sort.Strings(names)
}

// Parse reads and validates one vocabulary file (JSON). Every rule must use a
// declared code and a pattern that compiles. Used for the embedded vocabularies
// and for vocabularies inside user-defined packages.
func Parse(b []byte) (*Vocabulary, error) {
	v := &Vocabulary{}
	if err := json.Unmarshal(b, v); err != nil {
		return nil, err
	}
	declared := map[string]bool{}
	for _, c := range v.Codes {
		declared[c.Code] = true
	}
	for i := range v.Rules {
		r := &v.Rules[i]
		if !declared[r.Code] {
			return nil, fmt.Errorf("%s: rule %q uses undeclared code %q", v.Field, r.ID, r.Code)
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return nil, fmt.Errorf("%s: rule %q: %w", v.Field, r.ID, err)
		}
		r.re = re
	}
	return v, nil
}

// Fields lists the available vocabularies.
func Fields() []string {
	once.Do(load)
	return names
}

// Load returns the vocabulary for a field such as "Decision".
func Load(field string) (*Vocabulary, error) {
	once.Do(load)
	if err != nil {
		return nil, err
	}
	v, ok := all[field]
	if !ok {
		return nil, fmt.Errorf("unknown vocabulary %q (have %s)", field, strings.Join(names, ", "))
	}
	return v, nil
}

// Key removes surface noise only: case, runs of whitespace, padding.
func Key(raw string) string {
	return strings.ToUpper(strings.Join(strings.Fields(raw), " "))
}

// Normalise maps one raw label to a canonical code.
func (v *Vocabulary) Normalise(raw string) Result {
	k := Key(raw)
	for _, r := range v.Rules {
		if r.re.MatchString(k) {
			return Result{Code: r.Code, Rule: r.ID, Mapped: true}
		}
	}
	return Result{}
}

// Enum lists the codes a record may hold (NONE excluded: blank is an absent value).
func (v *Vocabulary) Enum() []string {
	var out []string
	for _, c := range v.Codes {
		if c.Code != None {
			out = append(out, c.Code)
		}
	}
	return out
}
