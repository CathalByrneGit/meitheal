package web

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
	"github.com/CathalByrneGit/meitheal/returns"
)

func exportReq(t *testing.T, h http.Handler, body map[string]any) (int, http.Header, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	w := do(h, "POST", "/api/export", "127.0.0.1:8080", "", string(b))
	return w.Code, w.Header(), w.Body.String()
}

func TestExportJSONLMatchesCLI(t *testing.T) {
	rows := realRows(t)
	p, _ := packages.Planning()
	res, err := returns.Parse(p, rows, returns.Options{Period: "2025"})
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	enc := json.NewEncoder(&want)
	for _, r := range res.Records {
		enc.Encode(r)
	}
	code, hdr, body := exportReq(t, testHandler(t, ""), map[string]any{"package": "planning-returns", "rows": rows, "period": "2025", "format": "jsonl"})
	if code != 200 || body != want.String() {
		t.Fatalf("%d: export differs from the CLI encoding (%d vs %d bytes)", code, len(body), want.Len())
	}
	if cd := hdr.Get("Content-Disposition"); cd != `attachment; filename="planning-returns-2025.jsonl"` {
		t.Errorf("Content-Disposition = %q", cd)
	}
}

func TestExportRefusedWithErrors(t *testing.T) {
	rows := realRows(t)
	rows[1][col(t, rows[0], "Dwellings_rec")] = "1!"
	rows[1][col(t, rows[0], "CommercialBuildings_rec")] = "23d"
	code, hdr, body := exportReq(t, testHandler(t, ""), map[string]any{"package": "planning-returns", "rows": rows, "format": "csv"})
	if code != http.StatusConflict || hdr.Get("Content-Disposition") != "" || !strings.Contains(body, "error") {
		t.Fatalf("%d %q %.200s", code, hdr.Get("Content-Disposition"), body)
	}
}

func TestExportBadFormat(t *testing.T) {
	for _, f := range []string{"xml", ""} {
		code, _, _ := exportReq(t, testHandler(t, ""), map[string]any{"package": "planning-returns", "rows": realRows(t), "format": f})
		if code != 400 {
			t.Errorf("format %q: %d", f, code)
		}
	}
}

func TestExportCSVBlankIsNotZero(t *testing.T) {
	code, hdr, body := exportReq(t, testHandler(t, ""), map[string]any{"package": "planning-returns", "rows": realRows(t), "format": "csv"})
	if code != 200 || !strings.HasSuffix(hdr.Get("Content-Disposition"), `.csv"`) {
		t.Fatalf("%d %q", code, hdr.Get("Content-Disposition"))
	}
	recs, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	c := col(t, recs[0], "received.dwellings")
	seen := map[string]string{}
	for _, r := range recs[1:] {
		seen[r[0]] = r[c]
	}
	if len(recs) != 33 || recs[0][0] != "entity" || seen["Carlow County Council"] != "159" || seen["Ireland"] == "" {
		t.Fatalf("rows %d header %v carlow=%q", len(recs), recs[0][:3], seen["Carlow County Council"])
	}
	if v, ok := seen["Mayo County Council"]; !ok || v != "" {
		t.Errorf("a value that was not read must be empty, not zero: %q", v)
	}
}

func TestExportCSVQuoting(t *testing.T) {
	const name = `Smith, "Jr" Farm
North`
	fsys := fstest.MapFS{
		"manifest.json": {Data: []byte(`{"name":"farms","version":"0.1.0","kind":"table-return","entities":"entities.json","headings":"headings.json","entityColumn":"farm","measures":[],"repeating":[],"constraints":[{"id":"nonneg","type":"nonNegative","severity":"error"}]}`)},
		"headings.json": {Data: []byte(`{"field":"H","codes":[{"code":"farm","description":"Farm"},{"code":"qty","description":"Quantity"},{"code":"cost","description":"Cost"}],"rules":[{"id":"f","pattern":"^FARM$","code":"farm"},{"id":"q","pattern":"^QTY$","code":"qty"},{"id":"c","pattern":"^COST$","code":"cost"}]}`)},
		"entities.json": {Data: []byte(`{"entities":[{"name":` + string(mustJSON(name)) + `,"aliases":["Smith Jr Farm"]}]}`)},
	}
	p, err := pack.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	h, err := Handler(Config{Addr: "127.0.0.1:8080", Packages: []*pack.Package{p}})
	if err != nil {
		t.Fatal(err)
	}
	code, _, body := exportReq(t, h, map[string]any{"package": "farms", "rows": [][]string{{"Farm", "Qty", "Cost"}, {"Smith Jr Farm", "12", "3400"}}, "format": "csv"})
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	recs, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(recs) != 2 || recs[1][0] != name || recs[1][2] != "3400" {
		t.Fatalf("round trip failed: %v %q", err, recs)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
