package pack_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
)

func TestAuthorityResolution(t *testing.T) {
	p, err := packages.Planning()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"Carlow County Council", "Carlow County Council", true},
		{"CARLOW COUNTY COUNCIL", "Carlow County Council", true},
		{"Carlow", "Carlow County Council", true}, // unique prefix
		{"Dún Laoghaire-Rathdown County Council", "Dun Laoghaire Rathdown County Council", true},
		{"Limerick City and County Council", "Limerick County Council", true},
		{"Carlow Countv Council", "Carlow County Council", true}, // one OCR slip
		{"Cork", "", false}, // City or County: ambiguous
		{"Notes", "", false},
	}
	for _, c := range cases {
		got, _, ok := p.Resolve(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestPlanningPackageKeys(t *testing.T) {
	p, _ := packages.Planning()
	got := strings.Join(p.Expand("received.*"), ",")
	if !strings.HasPrefix(got, "received.dwellings,received.commercial_buildings") || len(p.Expand("refused.*")) != 8 {
		t.Fatalf("received.* = %s", got)
	}
	if len(p.Expand("all_refused")) != 1 || p.Expand("nope") != nil {
		t.Fatal("single-key expansion")
	}
}

// ---- a user-written package must be checked when it is loaded ----

const headings = `{"field":"H","codes":[{"code":"entity","description":"e"},{"code":"a","description":"a"},{"code":"b","description":"b"},{"code":"total","description":"t"}],
 "rules":[{"id":"e","pattern":"^NAME$","code":"entity"},{"id":"a","pattern":"^A$","code":"a"},{"id":"b","pattern":"^B$","code":"b"},{"id":"t","pattern":"^TOTAL$","code":"total"}]}`
const entities = `{"entities":[{"name":"Alpha","aliases":[]}]}`

func manifest(constraints string) string {
	return `{"name":"mine","version":"0.1.0","kind":"table-return","entities":"entities.json","headings":"headings.json",
	 "entityColumn":"entity","measures":[],"repeating":[],"constraints":` + constraints + `}`
}

func load(constraints string) error {
	_, err := pack.Load(fstest.MapFS{
		"manifest.json": {Data: []byte(manifest(constraints))},
		"headings.json": {Data: []byte(headings)},
		"entities.json": {Data: []byte(entities)},
	})
	return err
}

func TestMinimalUserPackageLoads(t *testing.T) {
	if err := load(`[{"id":"sum","type":"sumEquals","severity":"error","parts":["a","b"],"total":"total"}]`); err != nil {
		t.Fatal(err)
	}
}

func TestBadPackagesAreRefusedWithAReason(t *testing.T) {
	for name, c := range map[string]struct{ constraints, want string }{
		"unknown column": {`[{"id":"s","type":"sumEquals","severity":"error","parts":["zzz"],"total":"total"}]`, "matches no column"},
		"unknown type":   {`[{"id":"s","type":"magic","severity":"error"}]`, "unknown type"},
		"bad severity":   {`[{"id":"s","type":"nonNegative","severity":"fatal"}]`, "severity"},
		"duplicate id":   {`[{"id":"s","type":"nonNegative","severity":"error"},{"id":"s","type":"nonNegative","severity":"error"}]`, "unique"},
		"two totals":     {`[{"id":"s","type":"sumEquals","severity":"error","parts":["a"],"total":"a.*"}]`, "exactly one"},
	} {
		err := load(c.constraints)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}

// Standard Jaro-Winkler reference values (Winkler 1990 and common test sets).
func TestJaroWinklerReferenceValues(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want float64
	}{
		{"MARTHA", "MARHTA", 0.9611},
		{"DWAYNE", "DUANE", 0.84},
		{"DIXON", "DICKSONX", 0.8133},
		{"abc", "abc", 1},
		{"abc", "xyz", 0},
	} {
		if got := pack.JaroWinkler(c.a, c.b); got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("JaroWinkler(%q, %q) = %.4f, want %.4f", c.a, c.b, got, c.want)
		}
	}
}

func TestFuzzyHeadingFallbackIsFlaggedAndConservative(t *testing.T) {
	p, _ := packages.Planning()
	// A rule matches: not fuzzy.
	if m, ok := p.MapHeading("Dwellings rec"); !ok || m.Fuzzy || m.Code != "dwellings" {
		t.Errorf("rule match: %+v %v", m, ok)
	}
	// A typo no rule matches: caught by similarity, marked fuzzy.
	if m, ok := p.MapHeading("Dwelings rec"); !ok || !m.Fuzzy || m.Code != "dwellings" || m.Score < 0.92 {
		t.Errorf("typo: %+v %v", m, ok)
	}
	// Unrelated or too-short headings are not guessed.
	for _, h := range []string{"Notes", "Comments", "No.", "159", "Contact"} {
		if m, ok := p.MapHeading(h); ok {
			t.Errorf("%q must not map, got %+v", h, m)
		}
	}
}

func TestFuzzyDisabled(t *testing.T) {
	p, _ := packages.Planning()
	p.Fuzzy.Disabled = true
	if _, ok := p.MapHeading("Dwelings rec"); ok {
		t.Error("fuzzy matching is disabled, the typo must not map")
	}
}

func TestFuzzyConfigIsValidated(t *testing.T) {
	bad := strings.Replace(manifest(`[]`), `"measures"`, `"fuzzy":{"threshold":1.5},"measures"`, 1)
	_, err := pack.Load(fstest.MapFS{
		"manifest.json": {Data: []byte(bad)}, "headings.json": {Data: []byte(headings)}, "entities.json": {Data: []byte(entities)},
	})
	if err == nil || !strings.Contains(err.Error(), "threshold") {
		t.Fatalf("err = %v", err)
	}
}

func readPlanning(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS("../packages/planning-returns")
}
