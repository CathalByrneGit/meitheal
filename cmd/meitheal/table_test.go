package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/CathalByrneGit/meitheal/packages"
	"github.com/CathalByrneGit/meitheal/xlsx"
)

func TestReadTable(t *testing.T) {
	pkg, err := packages.Planning()
	if err != nil {
		t.Fatal(err)
	}
	var got [2][][]string
	for i, ext := range []string{"csv", "xlsx"} {
		f, err := os.Open("../../testdata/planning_returns_2025." + ext)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if got[i], _, err = readTable(f, pkg, ""); err != nil {
			t.Fatal(ext, err)
		}
	}
	if !reflect.DeepEqual(got[0], got[1]) {
		t.Error("CSV and Excel differ")
	}
	if _, _, err := readTable(strings.NewReader("a,b\n"), pkg, "Data"); err == nil {
		t.Error("-sheet with a CSV should fail")
	}
}

func TestPickSheet(t *testing.T) {
	pkg, err := packages.Planning()
	if err != nil {
		t.Fatal(err)
	}
	table := [][]string{{"Planning Authority", "Dwellings", "Commercial buildings", "Agricultural buildings"}, {"Carlow County Council", "1", "2", "3"}}
	notes := xlsx.Sheet{Name: "Notes", Rows: [][]string{{"hello"}}}
	a, b := xlsx.Sheet{Name: "2024", Rows: table}, xlsx.Sheet{Name: "Q2", Rows: table}
	for _, c := range []struct {
		sheets     []xlsx.Sheet
		want, name string
		says       string
	}{
		{[]xlsx.Sheet{notes, a}, "", "2024", ""},
		{[]xlsx.Sheet{notes, a, b}, "", "", "more than one sheet"},
		{[]xlsx.Sheet{notes, a, b}, "q2", "Q2", ""},
		{[]xlsx.Sheet{notes, a, b}, "3", "Q2", ""},
		{[]xlsx.Sheet{notes, a, b}, "2024", "2024", ""},
		{[]xlsx.Sheet{notes, a}, "Q9", "", `no sheet "Q9"`},
		{[]xlsx.Sheet{notes, notes}, "", "", "no header row"},
	} {
		s, err := pickSheet(&xlsx.Workbook{Sheets: c.sheets}, pkg, c.want)
		switch {
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
			t.Errorf("%q: error %v, want %q", c.want, err, c.says)
		case c.says == "" && (err != nil || s.Name != c.name):
			t.Errorf("%q: %v %v, want %s", c.want, s, err, c.name)
		}
	}
}
