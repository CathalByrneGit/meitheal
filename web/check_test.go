package web

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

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

type checkOut struct {
	Header   int `json:"header"`
	Headings []struct {
		Index  int    `json:"index"`
		Key    string `json:"key"`
		Fuzzy  bool   `json:"fuzzy"`
		Pinned bool   `json:"pinned"`
	} `json:"headings"`
	Rows []struct {
		Entity string `json:"entity"`
		Cells  []struct {
			Raw    string `json:"raw"`
			Key    string `json:"key"`
			Status string `json:"status"`
		} `json:"cells"`
	} `json:"rows"`
	Records  []map[string]any `json:"records"`
	Issues   []map[string]any `json:"issues"`
	Errors   int              `json:"errors"`
	Warnings int              `json:"warnings"`
	Error    string           `json:"error"`
}

func post(t *testing.T, path string, body map[string]any) (int, checkOut, string) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := do(testHandler(t, ""), "POST", path, "127.0.0.1:8080", "", string(b))
	var out checkOut
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

func col(t *testing.T, header []string, name string) int {
	t.Helper()
	for i, h := range header {
		if h == name {
			return i
		}
	}
	t.Fatalf("no column %q", name)
	return -1
}

func TestCheckRealTable(t *testing.T) {
	code, out, body := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": realRows(t), "period": "2025"})
	if code != 200 || out.Header != 0 || len(out.Records) != 32 || out.Errors != 0 || out.Warnings != 0 {
		t.Fatalf("%d header=%d records=%d errors=%d warnings=%d: %.300s", code, out.Header, len(out.Records), out.Errors, out.Warnings, body)
	}
	if len(out.Rows) != 32 || out.Rows[0].Entity == "" || len(out.Rows[0].Cells) != len(realRows(t)[1]) {
		t.Errorf("rows: %d", len(out.Rows))
	}
}

func TestCheckRepairsLookalike(t *testing.T) {
	rows := realRows(t)
	c := col(t, rows[0], "OtherFunctionalCategories_rec")
	r := 1
	rows[r][c] = "o"
	code, out, body := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": rows})
	if code != 200 || out.Errors != 0 || out.Warnings != 1 || out.Rows[r-1].Cells[c].Status != "repaired" {
		t.Fatalf("%d errors=%d warnings=%d status=%q: %.300s", code, out.Errors, out.Warnings, out.Rows[r-1].Cells[c].Status, body)
	}
}

var fuzzyRows = [][]string{{"Planning Authority", "Dwelings rec", "Commercial buildings", "Agricultural buildings"}, {"Carlow County Council", "159", "15", "28"}}

func TestCheckPin(t *testing.T) {
	_, plain, _ := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": fuzzyRows})
	if !plain.Headings[1].Fuzzy || plain.Warnings != 1 {
		t.Fatalf("without a pin the heading is fuzzy and warned: %+v", plain)
	}
	code, out, body := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": fuzzyRows, "pin": map[string]string{"1": "dwellings"}})
	if code != 200 || !out.Headings[1].Pinned || out.Headings[1].Fuzzy || out.Warnings != 0 {
		t.Fatalf("%d: %.300s", code, body)
	}
}

func TestCheckBadPin(t *testing.T) {
	for pin, want := range map[string]int{`{"99":"dwellings"}`: 422, `{"1":"nonsense"}`: 422, `{"x":"dwellings"}`: 400, `{"-1":"dwellings"}`: 400} {
		var p map[string]string
		json.Unmarshal([]byte(pin), &p)
		code, out, _ := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": fuzzyRows, "pin": p})
		if code != want || out.Error == "" {
			t.Errorf("pin %s: %d %q, want %d with a message", pin, code, out.Error, want)
		}
	}
}

func TestCheckNoHeaderAndUnknownPackage(t *testing.T) {
	code, out, _ := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": [][]string{{"a", "b"}, {"1", "2"}}})
	if code != 422 || !strings.Contains(out.Error, "no header row") {
		t.Errorf("no header: %d %q", code, out.Error)
	}
	code, _, _ = post(t, "/api/check", map[string]any{"package": "nope", "rows": fuzzyRows})
	if code != 404 {
		t.Errorf("unknown package: %d", code)
	}
	w := do(testHandler(t, ""), "POST", "/api/check", "127.0.0.1:8080", "", "{not json")
	if w.Code != 400 {
		t.Errorf("malformed json: %d", w.Code)
	}
}

func TestCheckBodyLimit(t *testing.T) {
	w := do(testHandler(t, ""), "POST", "/api/check", "127.0.0.1:8080", "", `{"package":"planning-returns","rows":[["`+strings.Repeat("x", 17<<20)+`"]]}`)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d", w.Code)
	}
}

func TestCheckFiveThousandRows(t *testing.T) {
	rows := realRows(t)[:2]
	for len(rows) < 5001 {
		rows = append(rows, rows[1])
	}
	start := time.Now()
	code, out, _ := post(t, "/api/check", map[string]any{"package": "planning-returns", "rows": rows})
	if code != 200 || len(out.Records) != 5000 {
		t.Fatalf("%d records=%d", code, len(out.Records))
	}
	// The race detector makes this about ten times slower, so the budget applies to normal builds.
	if d := time.Since(start); d > time.Second && !raceEnabled {
		t.Errorf("took %v", d)
	}
}

func TestPackageDetail(t *testing.T) {
	w := do(testHandler(t, ""), "GET", "/api/packages/planning-returns", "127.0.0.1:8080", "", "")
	var d struct {
		Columns     []string                             `json:"columns"`
		Codes       []struct{ Code, Description string } `json:"codes"`
		Constraints []struct{ ID, Severity string }      `json:"constraints"`
		NotChecked  []struct{ ID, Reason string }        `json:"notChecked"`
		Entities    []string                             `json:"entities"`
	}
	json.Unmarshal(w.Body.Bytes(), &d)
	if w.Code != 200 || len(d.Columns) != 21 || len(d.Constraints) != 4 || len(d.Entities) != 32 || len(d.Codes) < 10 {
		t.Fatalf("%d %+v", w.Code, d)
	}
	found := false
	for _, n := range d.NotChecked {
		found = found || (n.ID == "national-total-equals-sum" && n.Reason != "")
	}
	if !found {
		t.Errorf("notChecked: %+v", d.NotChecked)
	}
	if w := do(testHandler(t, ""), "GET", "/api/packages/nope", "127.0.0.1:8080", "", ""); w.Code != 404 {
		t.Errorf("unknown package: %d", w.Code)
	}
}
