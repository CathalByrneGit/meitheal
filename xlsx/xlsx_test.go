package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

type sheetSrc struct{ name, state, xml string }

const styles = `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="dd\-mmm\-yy"/><numFmt numFmtId="165" formatCode="#,##0&quot; days&quot;"/><numFmt numFmtId="166" formatCode="[Red]0.0%"/><numFmt numFmtId="167" formatCode="[h]:mm"/></numFmts>
<cellStyleXfs><xf numFmtId="14"/></cellStyleXfs>
<cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="9"/><xf numFmtId="164"/><xf numFmtId="165"/><xf numFmtId="166"/><xf numFmtId="167"/><xf numFmtId="3"/><xf numFmtId="22"/></cellXfs></styleSheet>`

const shared = `<sst><si><t>plain</t></si><si><r><t>Dwell</t></r><r><t xml:space="preserve">ings </t></r><rPh><t>NO</t></rPh></si><si><t>two_x000A_lines</t></si></sst>`

// build makes a workbook from the inside of each sheet.
func build(t *testing.T, pr string, sheets ...sheetSrc) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, _ := z.Create(name)
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>` + body))
	}
	const r = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	add("_rels/.rels", `<Relationships><Relationship Id="a" Type="`+r+`/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	var list, rels strings.Builder
	for i, s := range sheets {
		fmt.Fprintf(&list, `<sheet name=%q sheetId="%d" state=%q r:id="r%d"/>`, s.name, i+1, s.state, i)
		// Absolute and relative targets are both in use.
		target := fmt.Sprintf("worksheets/s%d.xml", i)
		if i%2 == 1 {
			target = "/xl/" + target
		}
		fmt.Fprintf(&rels, `<Relationship Id="r%d" Type="%s/worksheet" Target="%s"/>`, i, r, target)
		add(fmt.Sprintf("xl/worksheets/s%d.xml", i), "<worksheet>"+s.xml+"</worksheet>")
	}
	add("xl/workbook.xml", `<workbook xmlns:r="`+r+`"><workbookPr `+pr+`/><sheets>`+list.String()+`</sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships>`+rels.String()+`<Relationship Id="x" Type="`+r+`/styles" Target="styles.xml"/><Relationship Id="y" Type="`+r+`/sharedStrings" Target="sharedStrings.xml"/></Relationships>`)
	add("xl/styles.xml", styles)
	add("xl/sharedStrings.xml", shared)
	z.Close()
	return buf.Bytes()
}

// one reads a single cell.
func one(t *testing.T, pr, cell string) string {
	t.Helper()
	wb, err := Read(build(t, pr, sheetSrc{"S", "visible", `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>x</t></is></c>` + cell + `</row></sheetData>`}))
	if err != nil {
		t.Fatalf("%s: %v", cell, err)
	}
	if r := wb.Sheets[0].Rows[0]; len(r) > 1 {
		return r[1]
	}
	return ""
}

func TestCells(t *testing.T) {
	for _, c := range []struct{ cell, want string }{
		{`<c r="B1"><v>159</v></c>`, "159"},
		{`<c r="B1"><v>1.84E3</v></c>`, "1840"},
		{`<c r="B1"><f>SUM(A2:A9)</f><v>158.99999999999997</v></c>`, "159"},
		{`<c r="B1"><v>12.5</v></c>`, "12.5"},
		{`<c r="B1"><v>-3</v></c>`, "-3"},
		{`<c r="B1"><v>0</v></c>`, "0"},
		{`<c r="B1" s="7"><v>1840</v></c>`, "1840"},
		{`<c r="B1" s="4"><v>40</v></c>`, "40"}, // "days" in quotes is not a date
		// Numbers that are not counts must not look like counts.
		{`<c r="B1" s="1"><v>45658</v></c>`, "2025-01-01"},
		{`<c r="B1" s="3"><v>45658</v></c>`, "2025-01-01"},
		{`<c r="B1" s="1"><v>1</v></c>`, "1900-01-01"},
		{`<c r="B1" s="1"><v>61</v></c>`, "1900-03-01"},
		{`<c r="B1" s="8"><v>45658.5</v></c>`, "2025-01-01 12:00:00"},
		{`<c r="B1" s="6"><v>0.25</v></c>`, "06:00:00"},
		{`<c r="B1" s="2"><v>1</v></c>`, "100%"},
		{`<c r="B1" s="5"><v>0.07</v></c>`, "7%"},
		{`<c r="B1" t="e"><f>A1/0</f><v>#DIV/0!</v></c>`, "#DIV/0!"},
		{`<c r="B1" t="b"><v>1</v></c>`, "TRUE"},
		// A formula nobody has calculated is not a blank.
		{`<c r="B1"><f>SUM(A2:A9)</f></c>`, "=SUM(A2:A9)"},
		{`<c r="B1"><f>SUM(A2:A9)</f><v/></c>`, "=SUM(A2:A9)"},
		{`<c r="B1" t="str"><f>IF(A1,"","")</f><v></v></c>`, ""},
		{`<c r="B1" t="str"><f>A1</f><v>46o</v></c>`, "46o"},
		{`<c r="B1" t="s"><v>1</v></c>`, "Dwellings "},
		{`<c r="B1" t="s"><v>2</v></c>`, "two\nlines"},
		{`<c r="B1" s="1"/>`, ""},
		{`<c t="s"><v>0</v></c>`, "plain"}, // no reference: the next column
	} {
		if got := one(t, "", c.cell); got != c.want {
			t.Errorf("%s: %q, want %q", c.cell, got, c.want)
		}
	}
	if got := one(t, `date1904="1"`, `<c r="B1" s="1"><v>1</v></c>`); got != "1904-01-02" {
		t.Errorf("1904 dates: %q", got)
	}
}

func TestLayout(t *testing.T) {
	wb, err := Read(build(t, "",
		sheetSrc{"Cover", "visible", `<sheetData><row r="3"><c r="C3"><v>7</v></c></row><row r="5" hidden="1"><c r="A5"><v>8</v></c></row><row r="900"><c r="Z900" s="1"/></row></sheetData><mergeCells><mergeCell ref="C3:D3"/></mergeCells>`},
		sheetSrc{"Empty", "visible", `<sheetData/>`},
		sheetSrc{"Lookups", "hidden", `<sheetData><row><c><v>1</v></c></row></sheetData>`},
		sheetSrc{"Data", "visible", `<sheetData><row><c><v>1</v></c><c><v>2</v></c></row><row><c><v>3</v></c></row></sheetData>`}))
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[1].Name != "Data" || !reflect.DeepEqual(wb.Hidden, []string{"Lookups"}) {
		t.Fatalf("%+v", wb)
	}
	if want := [][]string{{}, {}, {"", "", "7"}, {}, {"8", "", ""}}; !reflect.DeepEqual(wb.Sheets[0].Rows, want) {
		t.Errorf("rows keep their place: %q", wb.Sheets[0].Rows)
	}
	if n := strings.Join(wb.Sheets[0].Notes, "|"); !strings.Contains(n, "1 hidden") || !strings.Contains(n, "merged") {
		t.Errorf("notes: %s", n)
	}
	if want := [][]string{{"1", "2"}, {"3", ""}}; !reflect.DeepEqual(wb.Sheets[1].Rows, want) {
		t.Errorf("no references: %q", wb.Sheets[1].Rows)
	}
}

func TestRefusals(t *testing.T) {
	sheet := func(x string) []byte { return build(t, "", sheetSrc{"S", "visible", x}) }
	docx := func() []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, _ := z.Create("word/document.xml")
		w.Write([]byte("<x/>"))
		z.Close()
		return b.Bytes()
	}()
	for name, c := range map[string]struct {
		data []byte
		says string
	}{
		"xls or password": {[]byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"), "password"},
		"cut short":       {sheet(`<sheetData/>`)[:200], "damaged"},
		"word":            {docx, "not an Excel workbook"},
		"empty":           {sheet(`<sheetData/>`), "no rows found"},
		"bad reference":   {sheet(`<sheetData><row><c r="A0"><v>1</v></c></row></sheetData>`), "bad cell reference"},
		"far column":      {sheet(`<sheetData><row><c r="XFE1"><v>1</v></c></row></sheetData>`), "bad cell reference"},
		"bad string":      {sheet(`<sheetData><row><c t="s"><v>9</v></c></row></sheetData>`), "bad shared string"},
		"broken xml":      {sheet(`<sheetData><row>`), "damaged"},
	} {
		if _, err := Read(c.data); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLimits(t *testing.T) {
	u, c, x := maxUnpacked, maxCells, maxText
	defer func() { maxUnpacked, maxCells, maxText = u, c, x }()
	data := build(t, "", sheetSrc{"S", "visible", `<sheetData><row><c r="J1" t="inlineStr"><is><t>abcdef</t></is></c></row></sheetData>`})
	if _, err := Read(data); err != nil {
		t.Fatal(err)
	}
	for _, set := range []func(){func() { maxUnpacked = 500 }, func() { maxCells = 9 }, func() { maxText = 5 }} {
		maxUnpacked, maxCells, maxText = u, c, x
		set()
		if _, err := Read(data); err != errTooBig && (err == nil || !strings.Contains(err.Error(), "too large")) {
			t.Errorf("limit not applied: %v", err)
		}
	}
}

func TestRealReturn(t *testing.T) {
	data, err := os.ReadFile("../testdata/planning_returns_2025.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.ReadFile("../testdata/planning_returns_2025.csv")
	if err != nil {
		t.Fatal(err)
	}
	want, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(f, []byte("\xef\xbb\xbf")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(wb.Sheets[0].Rows, want) {
		t.Error("the Excel cells differ from the CSV cells")
	}
}

func FuzzRead(f *testing.F) {
	data, _ := os.ReadFile("../testdata/planning_returns_2025.xlsx")
	f.Add(data)
	f.Fuzz(func(t *testing.T, b []byte) { Read(b) })
}

// FuzzSheet fuzzes the XML inside the zip, which FuzzRead rarely reaches.
func FuzzSheet(f *testing.F) {
	f.Add(`<sheetData><row r="2"><c r="B2" s="1"><f>A1</f><v>4.5</v></c></row></sheetData>`)
	f.Add(`<sheetData><row><c t="s"><v>1</v></c><c t="inlineStr"><is><r><t>a_x000D_</t></r></is></c></row></sheetData>`)
	f.Fuzz(func(t *testing.T, x string) { Read(build(t, "", sheetSrc{"S", "visible", x})) })
}
