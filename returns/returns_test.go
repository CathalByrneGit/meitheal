package returns

import (
	"encoding/csv"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CathalByrneGit/meitheal/model"
	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
)

func planning(t *testing.T) *pack.Package {
	t.Helper()
	p, err := packages.Planning()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func realRows(t *testing.T) [][]string {
	t.Helper()
	f, err := os.Open("../testdata/planning_returns_2025.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	rows[0][0] = strings.TrimPrefix(rows[0][0], "\ufeff")
	return rows
}

func errorsOf(is []model.Issue) (n int) {
	for _, i := range is {
		if i.Severity == model.Error {
			n++
		}
	}
	return
}

// The real Department table must parse with no errors: 32 rows (31 authorities and
// the national row), every complete row adds up.
func TestRealTableParsesClean(t *testing.T) {
	res, err := Parse(planning(t), realRows(t), Options{Period: "2025"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Records) != 32 {
		t.Fatalf("got %d returns, want 32", len(res.Records))
	}
	if n := errorsOf(res.Issues); n != 0 {
		t.Fatalf("%d errors on the real table: %v", n, res.Issues)
	}
	byID := map[string]Record{}
	for _, r := range res.Records {
		byID[r.EntityID] = r
	}
	c := byID["carlow-county-council"].Values
	if c["received.dwellings"] != 159 || c["all_valid_received"] != 251 || c["refused.dwellings"] != 12 || c["all_refused"] != 17 {
		t.Errorf("carlow: %v", c)
	}
	if !byID["ireland"].Total {
		t.Error("the Ireland row should be marked as the total row")
	}
	// Mayo is blank apart from totals in the source: blanks stay missing, they are not zeros.
	if _, ok := byID["mayo-county-council"].Values["received.dwellings"]; ok {
		t.Error("mayo dwellings should be missing")
	}
}

const header = "Planning Authority|Dwellings|Commercial buildings|Agricultural buildings|Industrial buildings|Govt health education|Other social use|Civil engineering|Other categories|All valid received"

// carlow is a real row of the 2025 table: eight categories adding up to 251.
var carlow = []string{"Carlow County Council", "159", "15", "28", "19", "13", "10", "7", "0", "251"}

// row copies carlow and overrides cells by column index.
func row(over map[int]string) []string {
	r := append([]string(nil), carlow...)
	for i, v := range over {
		r[i] = v
	}
	return r
}

func table(rows ...[]string) [][]string {
	return append([][]string{strings.Split(header, "|")}, rows...)
}

func find(is []model.Issue, sub string) *model.Issue {
	for i := range is {
		if strings.Contains(is[i].Field+" "+is[i].Message, sub) {
			return &is[i]
		}
	}
	return nil
}

func TestCleanRowHasNoIssues(t *testing.T) {
	res, err := Parse(planning(t), table(row(nil)), Options{})
	if err != nil || len(res.Issues) != 0 {
		t.Fatalf("%v %v", err, res.Issues)
	}
}

func TestWrongSumIsAnError(t *testing.T) {
	res, _ := Parse(planning(t), table(row(map[int]string{9: "250"})), Options{})
	if i := find(res.Issues, "add up to 251"); i == nil || i.Severity != model.Error {
		t.Fatalf("want a sum error, got %v", res.Issues)
	}
}

func TestLookalikeDigitsAreRepairedAndFlagged(t *testing.T) {
	res, _ := Parse(planning(t), table(row(map[int]string{8: "o"})), Options{})
	r := res.Records[0]
	if v, ok := r.Values["received.other_categories"]; !ok || v != 0 {
		t.Fatalf("other_categories: %v %v", v, ok)
	}
	if i := find(res.Issues, "other_categories"); i == nil || i.Severity != model.Warning {
		t.Fatalf("repair must be flagged as a warning: %v", res.Issues)
	}
	if errorsOf(res.Issues) != 0 {
		t.Fatalf("unexpected errors: %v", res.Issues)
	}
}

// One unreadable category is recovered from the total, and flagged.
func TestOneUnreadableCellIsInferredFromTotal(t *testing.T) {
	res, _ := Parse(planning(t), table(row(map[int]string{2: "23d"})), Options{})
	r := res.Records[0]
	if v, ok := r.Values["received.commercial_buildings"]; !ok || v != 15 {
		t.Fatalf("commercial: %v %v", v, ok)
	}
	if i := find(res.Issues, "inferred 15"); i == nil || i.Severity != model.Warning {
		t.Fatalf("inference must be a warning: %v", res.Issues)
	}
	if errorsOf(res.Issues) != 0 {
		t.Fatalf("an inferred cell must not also be an error: %v", res.Issues)
	}
}

// Two unreadable cells cannot be recovered: both are errors, nothing is guessed.
func TestTwoUnreadableCellsAreNotGuessed(t *testing.T) {
	res, _ := Parse(planning(t), table(row(map[int]string{1: "1!", 2: "23d"})), Options{})
	if errorsOf(res.Issues) != 2 {
		t.Fatalf("want 2 errors, got %v", res.Issues)
	}
	if _, ok := res.Records[0].Values["received.dwellings"]; ok {
		t.Error("unreadable cell must stay missing")
	}
}

func TestUnreadableTotalIsInferredFromCategories(t *testing.T) {
	res, _ := Parse(planning(t), table(row(map[int]string{9: "2!1"})), Options{})
	if v, ok := res.Records[0].Values["all_valid_received"]; !ok || v != 251 {
		t.Fatalf("total: %v %v", v, ok)
	}
	if find(res.Issues, "inferred 251") == nil {
		t.Fatalf("missing inference warning: %v", res.Issues)
	}
}

// With only some category columns the total cannot be checked, so nothing is claimed.
func TestPartialCategoriesAreNotChecked(t *testing.T) {
	rows := [][]string{
		{"Planning Authority", "Dwellings", "Commercial buildings", "Industrial buildings", "All valid received"},
		{"Carlow County Council", "159", "15", "19", "251"},
	}
	res, _ := Parse(planning(t), rows, Options{})
	if len(res.Issues) != 0 {
		t.Fatalf("a subset of categories must not be checked against the total: %v", res.Issues)
	}
}

func TestParseCount(t *testing.T) {
	for in, want := range map[string]int{"159": 159, " 1,527 ": 1527, "1 527": 1527} {
		if c := ParseCount(in); c.Value == nil || *c.Value != want || c.Status != Ok {
			t.Errorf("%q: %+v", in, c)
		}
	}
	for _, in := range []string{"", "-", "n/a"} {
		if c := ParseCount(in); c.Status != Blank || c.Value != nil {
			t.Errorf("%q should be blank: %+v", in, c)
		}
	}
	for _, in := range []string{"23d", "2!", "12abc", "1.5"} {
		if c := ParseCount(in); c.Status != Unreadable || c.Value != nil {
			t.Errorf("%q should be unreadable: %+v", in, c)
		}
	}
}

func TestHeaderAfterTitleRowsAndMeasureByOrder(t *testing.T) {
	rows := [][]string{
		{"Planning applications 2025", "", "", ""},
		{"Planning Authority", "Dwellings", "Dwellings", "All valid received", "All refused"},
		{"Carlow County Council", "159", "12", "159", "12"},
	}
	res, err := Parse(planning(t), rows, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Records[0]
	if r.Values["received.dwellings"] != 159 || r.Values["refused.dwellings"] != 12 {
		t.Fatalf("first occurrence is received, second refused: %+v", r)
	}
}

// The engine knows nothing about planning: a different package, with different
// entities, headings and constraints, parses and validates a different return.
func TestEngineWorksForAnotherPackage(t *testing.T) {
	const (
		headings = `{"field":"H","codes":[{"code":"quarter","description":"Quarter"},{"code":"net","description":"Net sales"},{"code":"vat","description":"VAT"},{"code":"gross","description":"Gross sales"}],
		 "rules":[{"id":"q","pattern":"^QUARTER$","code":"quarter"},{"id":"n","pattern":"^NET","code":"net"},{"id":"v","pattern":"^VAT","code":"vat"},{"id":"g","pattern":"^GROSS","code":"gross"}]}`
		entities = `{"entities":[{"name":"Q1 2026","aliases":[]},{"name":"Q2 2026","aliases":[]}],"total":{"name":"Year","aliases":[]}}`
		manifest = `{"name":"sales","version":"0.1.0","kind":"table-return","entities":"entities.json","headings":"headings.json","entityColumn":"quarter",
		 "measures":[],"repeating":[],"constraints":[
		  {"id":"gross","type":"sumEquals","severity":"error","parts":["net","vat"],"total":"gross"},
		  {"id":"nonneg","type":"nonNegative","severity":"error"}]}`
	)
	p, err := pack.Load(fstest.MapFS{
		"manifest.json": {Data: []byte(manifest)}, "headings.json": {Data: []byte(headings)}, "entities.json": {Data: []byte(entities)},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := [][]string{
		{"Quarter", "Net sales", "VAT", "Gross sales"},
		{"Q1 2026", "1000", "230", "1230"}, // adds up
		{"Q2 2026", "2000", "46o", "2460"}, // look-alike 'o' repaired to 0: 460, adds up
	}
	res, err := Parse(p, rows, Options{})
	if err != nil || errorsOf(res.Issues) != 0 || len(res.Records) != 2 {
		t.Fatalf("%v %v %v", err, res.Issues, res.Records)
	}
	if res.Records[1].Values["vat"] != 460 || res.Records[1].Package != "sales" {
		t.Fatalf("%+v", res.Records[1])
	}
	rows[1][3] = "1300"
	res, _ = Parse(p, rows, Options{})
	if find(res.Issues, "net+vat add up to 1230 but gross is 1300") == nil {
		t.Fatalf("constraint from the package was not applied: %v", res.Issues)
	}
}

// A package author can list aliases and write no rules at all: fuzzy matching
// maps the headings, and every such mapping is reported for confirmation.
func TestPackageWithAliasesAndNoRules(t *testing.T) {
	const (
		headings = `{"field":"H","codes":[
		  {"code":"farm","description":"Farm name"},
		  {"code":"quantity_tonnes","description":"Quantity in tonnes","aliases":["tonnes purchased","qty tonnes"]},
		  {"code":"cost_eur","description":"Total cost in euro","aliases":["cost","amount paid eur"]}],"rules":[]}`
		entities = `{"entities":[{"name":"Farm One","aliases":[]},{"name":"Farm Two","aliases":[]}]}`
		manifest = `{"name":"feed","version":"0.1.0","kind":"table-return","entities":"entities.json","headings":"headings.json","entityColumn":"farm",
		 "measures":[],"repeating":[],"constraints":[{"id":"nonneg","type":"nonNegative","severity":"error"}]}`
	)
	p, err := pack.Load(fstest.MapFS{
		"manifest.json": {Data: []byte(manifest)}, "headings.json": {Data: []byte(headings)}, "entities.json": {Data: []byte(entities)},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := [][]string{
		{"Farm Name", "Tonnes Purchased", "Total Cost (EUR)"},
		{"Farm One", "12", "3,400"},
		{"Farm Two", "8", "2200"},
	}
	res, err := Parse(p, rows, Options{})
	if err != nil || errorsOf(res.Issues) != 0 || len(res.Records) != 2 {
		t.Fatalf("%v %v %v", err, res.Issues, res.Records)
	}
	if res.Records[0].Values["quantity_tonnes"] != 12 || res.Records[0].Values["cost_eur"] != 3400 {
		t.Fatalf("%+v", res.Records[0])
	}
	fuzzy := 0
	for _, i := range res.Issues {
		if i.Field == "header" && strings.Contains(i.Message, "by similarity") {
			fuzzy++
		}
	}
	if fuzzy == 0 {
		t.Fatalf("fuzzy header mappings must be reported: %v", res.Issues)
	}
}
