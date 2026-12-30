package returns

import (
	"strings"
	"testing"
)

func TestRowsReportCellStates(t *testing.T) {
	rows := table(
		row(nil),                               // 0: clean
		row(map[int]string{8: "o"}),            // 1: look-alike, repaired
		row(map[int]string{2: "23d"}),          // 2: one unreadable, inferred from the total
		row(map[int]string{1: "1!", 2: "23d"}), // 3: two unreadable, not guessed
		row(map[int]string{8: "-"}),            // 4: blank
	)
	res, err := Parse(planning(t), rows, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 5 {
		t.Fatalf("want 5 rows, got %d", len(res.Rows))
	}
	cell := func(r, c int) CellResult { return res.Rows[r].Cells[c] }
	for r, rr := range res.Rows {
		if len(rr.Cells) != len(rows[r+1]) {
			t.Errorf("row %d: %d cells for %d input columns", r, len(rr.Cells), len(rows[r+1]))
		}
		if !rr.Recognised || rr.Entity != "Carlow County Council" || rr.Index != r+1 {
			t.Errorf("row %d header: %+v", r, rr)
		}
	}
	if c := cell(0, 0); c.Key != "" || c.Status != "" || c.Raw != "Carlow County Council" {
		t.Errorf("entity cell: %+v", c)
	}
	if c := cell(0, 1); c.Status != CellOK || c.Key != "received.dwellings" || c.Value == nil || *c.Value != 159 {
		t.Errorf("clean cell: %+v", c)
	}
	if c := cell(1, 8); c.Status != CellRepaired || c.Value == nil || *c.Value != 0 || c.Note == "" {
		t.Errorf("repaired cell: %+v", c)
	}
	if c := cell(2, 2); c.Status != CellInferred || c.Value == nil || *c.Value != 15 || c.Raw != "23d" {
		t.Errorf("inferred cell: %+v", c)
	}
	if c := cell(3, 1); c.Status != CellUnreadable || c.Value != nil {
		t.Errorf("unreadable cell: %+v", c)
	}
	if c := cell(4, 8); c.Status != CellBlank || c.Value != nil {
		t.Errorf("blank cell: %+v", c)
	}
}

func TestHeadingsReportMappingKinds(t *testing.T) {
	h := []string{"Planning Authority", "Dwelings rec", "Commercial buildings", "Agricultural buildings", "Notes"}
	rows := [][]string{h, {"Carlow County Council", "159", "15", "28", "see below"}}
	res, err := Parse(planning(t), rows, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Headings) != len(h) {
		t.Fatalf("want a result per header cell, got %d", len(res.Headings))
	}
	fz := res.Headings[1]
	if !fz.Mapped || !fz.Fuzzy || fz.Pinned || fz.Score < 0.92 || fz.Code != "dwellings" || fz.Key != "received.dwellings" || fz.Raw != "Dwelings rec" || fz.Index != 1 {
		t.Errorf("fuzzy heading: %+v", fz)
	}
	if rl := res.Headings[2]; !rl.Mapped || rl.Fuzzy || rl.Key != "received.commercial_buildings" {
		t.Errorf("rule heading: %+v", rl)
	}
	if nt := res.Headings[4]; nt.Mapped || nt.Key != "" || nt.Raw != "Notes" {
		t.Errorf("unmapped heading: %+v", nt)
	}
}

func TestUnrecognisedRowIsListed(t *testing.T) {
	res, err := Parse(planning(t), table(row(nil), append([]string{"Atlantis"}, carlow[1:]...)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Records) != 1 || len(res.Rows) != 2 {
		t.Fatalf("records %d rows %d", len(res.Records), len(res.Rows))
	}
	if r := res.Rows[1]; r.Recognised || r.Entity != "" || r.Label != "Atlantis" {
		t.Errorf("unrecognised row: %+v", r)
	}
}

func TestPinOverridesMapping(t *testing.T) {
	h := []string{"Planning Authority", "Dwelings rec", "Commercial buildings", "Agricultural buildings"}
	rows := [][]string{h, {"Carlow County Council", "159", "15", "28"}}
	res, err := Parse(planning(t), rows, Options{Pin: map[int]string{1: "dwellings"}})
	if err != nil {
		t.Fatal(err)
	}
	if hd := res.Headings[1]; !hd.Mapped || !hd.Pinned || hd.Fuzzy || hd.Key != "received.dwellings" {
		t.Errorf("pinned heading: %+v", hd)
	}
	if find(res.Issues, "by similarity") != nil {
		t.Errorf("a pinned heading must not raise a fuzzy warning: %v", res.Issues)
	}
	if res.Records[0].Values["received.dwellings"] != 159 {
		t.Errorf("values: %v", res.Records[0].Values)
	}
}

func TestPinMapsUnmappedHeading(t *testing.T) {
	h := append(strings.Split(header, "|"), "Notes")
	rows := [][]string{h, append(row(nil), "12")}
	res, err := Parse(planning(t), rows, Options{Pin: map[int]string{10: "deferred"}})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := res.Records[0].Values["deferred"]; !ok || v != 12 {
		t.Fatalf("deferred: %v %v", v, ok)
	}
}

func TestPinOutOfRange(t *testing.T) {
	_, err := Parse(planning(t), table(row(nil)), Options{Pin: map[int]string{99: "dwellings"}})
	if err == nil || !strings.Contains(err.Error(), "column 99 out of range") {
		t.Fatalf("err = %v", err)
	}
}

func TestPinUnknownCode(t *testing.T) {
	_, err := Parse(planning(t), table(row(nil)), Options{Pin: map[int]string{1: "nonsense"}})
	if err == nil || !strings.Contains(err.Error(), `unknown column "nonsense"`) {
		t.Fatalf("err = %v", err)
	}
}
