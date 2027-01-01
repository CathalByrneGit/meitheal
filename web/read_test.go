package web

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func upload(t *testing.T, h http.Handler, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	r := httptest.NewRequest("POST", "/api/read", &buf)
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

type readOut struct {
	Kind   string `json:"kind"`
	Tables []struct {
		Name string     `json:"name"`
		Rows [][]string `json:"rows"`
	} `json:"tables"`
	Note  string `json:"note"`
	Error string `json:"error"`
}

func decode(t *testing.T, w *httptest.ResponseRecorder) readOut {
	t.Helper()
	var o readOut
	json.Unmarshal(w.Body.Bytes(), &o)
	return o
}

func pngBytes() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

// fakeOCR writes an executable that stands in for ocrkit. It records its
// arguments in args.txt next to itself.
func fakeOCR(t *testing.T, body string) (bin, args string) {
	t.Helper()
	dir := t.TempDir()
	bin, args = filepath.Join(dir, "ocrkit"), filepath.Join(dir, "args.txt")
	script := "#!/bin/sh\necho \"$@\" >> '" + args + "'\nn=; prev=; for a in \"$@\"; do [ \"$prev\" = -table ] && n=$a; prev=$a; done\n" + body
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, args
}

const twoTables = `case $n in
0) printf 'A,B,C\n1,2,3\n';;
1) printf 'X,Y\n4,5\n';;
*) echo "error: scan.png: table $n out of range (document has 2)" >&2; exit 1;;
esac
`

func TestReadCSV(t *testing.T) {
	data, _ := os.ReadFile("../testdata/planning_returns_2025.csv")
	w := upload(t, testHandler(t, ""), "planning_returns_2025.csv", data)
	o := decode(t, w)
	if w.Code != 200 || o.Kind != "csv" || len(o.Tables) != 1 || len(o.Tables[0].Rows) != 33 || len(o.Tables[0].Rows[0]) != 23 {
		t.Fatalf("%d kind=%s tables=%d", w.Code, o.Kind, len(o.Tables))
	}
}

func TestReadCSVBOMAndRagged(t *testing.T) {
	w := upload(t, testHandler(t, ""), "x.csv", []byte("\ufeffa,b,c\n1,2\n3,4,5,6\n"))
	o := decode(t, w)
	if w.Code != 200 || len(o.Tables[0].Rows) != 3 || o.Tables[0].Rows[0][0] != "a" || len(o.Tables[0].Rows[1]) != 2 || len(o.Tables[0].Rows[2]) != 4 {
		t.Fatalf("%d %+v", w.Code, o)
	}
}

func TestReadEmpty(t *testing.T) {
	for _, data := range []string{"", "\n\n", "\ufeff"} {
		if w := upload(t, testHandler(t, ""), "x.csv", []byte(data)); w.Code != 422 || decode(t, w).Error == "" {
			t.Errorf("%q: %d %s", data, w.Code, w.Body)
		}
	}
}

func TestReadUnsupportedType(t *testing.T) {
	h := testHandler(t, "/bin/true")
	for name, data := range map[string][]byte{"evil.exe": []byte("MZ\x90\x00"), "scan.png": []byte("this is text, not a png"), "data.csv": []byte("\x00\x01\x02\xff\xfe binary"), "noext": []byte("a,b")} {
		if w := upload(t, h, name, data); w.Code != 415 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

func TestReadOCRWithFakeBinary(t *testing.T) {
	bin, args := fakeOCR(t, twoTables)
	w := upload(t, testHandler(t, bin), "scan.png", pngBytes())
	o := decode(t, w)
	if w.Code != 200 || o.Kind != "ocr" || len(o.Tables) != 2 || o.Tables[1].Rows[1][1] != "5" || o.Note == "" {
		t.Fatalf("%d %+v", w.Code, o)
	}
	got, _ := os.ReadFile(args)
	if !strings.Contains(string(got), "csv -what tables -model pleias-document -table 0 ") || !strings.Contains(string(got), "-table 2 ") {
		t.Errorf("ocrkit arguments: %q", got)
	}
}

func TestReadOCRMissing(t *testing.T) {
	w := upload(t, testHandler(t, ""), "scan.png", pngBytes())
	if w.Code != 501 || !strings.Contains(decode(t, w).Error, "ocrkit") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadOCRFailure(t *testing.T) {
	bin, _ := fakeOCR(t, "echo boom >&2; exit 1\n")
	w := upload(t, testHandler(t, bin), "scan.png", pngBytes())
	if w.Code != 502 || !strings.Contains(decode(t, w).Error, "boom") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadOCRFindsNoTable(t *testing.T) {
	bin, _ := fakeOCR(t, "echo 'error: scan.png: table 0 out of range (document has 0)' >&2; exit 1\n")
	w := upload(t, testHandler(t, bin), "scan.png", pngBytes())
	if w.Code != 422 || !strings.Contains(decode(t, w).Error, "no table") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadOCRTimeoutAndCleanup(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	old := ocrTimeout
	ocrTimeout = 300 * time.Millisecond
	defer func() { ocrTimeout = old }()
	bin, _ := fakeOCR(t, "exec sleep 5\n")
	w := upload(t, testHandler(t, bin), "scan.png", pngBytes())
	if w.Code != 504 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestReadOCRCleansUpOnSuccess(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	bin, _ := fakeOCR(t, twoTables)
	if w := upload(t, testHandler(t, bin), "scan.png", pngBytes()); w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestReadTooLarge(t *testing.T) {
	w := upload(t, testHandler(t, ""), "big.csv", bytes.Repeat([]byte("a,b\n"), 17<<20))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("%d", w.Code)
	}
}

// For a page with no table ocrkit does not run out of tables: every -table N
// gives the same page of text lines. That is not a table.
func TestReadOCRLineFallbackIsNotATable(t *testing.T) {
	bin, args := fakeOCR(t, "printf 'page,line,text,confidence,x0,y0,x1,y1\\n1,1,Dear Sir,0.99,1,2,3,4\\n1,2,Regards,0.98,1,2,3,4\\n'\n")
	w := upload(t, testHandler(t, bin), "letter.png", pngBytes())
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "no table") {
		t.Fatalf("want 422 no table, got %d %s", w.Code, w.Body.String())
	}
	if n := countLines(t, args); n != 1 {
		t.Fatalf("ocrkit should be run once, ran %d times", n)
	}
}

// An ocrkit that never says "out of range" must not give the same table again and again.
func TestReadOCRStopsAtARepeatedTable(t *testing.T) {
	bin, args := fakeOCR(t, "printf 'Planning Authority,Dwellings\\nCarlow,159\\n'\n")
	w := upload(t, testHandler(t, bin), "scan.png", pngBytes())
	if w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if got := len(decode(t, w).Tables); got != 1 {
		t.Fatalf("want 1 table, got %d", got)
	}
	if n := countLines(t, args); n != 2 {
		t.Fatalf("want 2 ocrkit runs (the table, then the repeat), got %d", n)
	}
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return len(strings.Split(strings.TrimSpace(string(b)), "\n"))
}

// The same return as CSV and as Excel gives the same cells.
func TestReadExcel(t *testing.T) {
	h := testHandler(t, "")
	c, _ := os.ReadFile("../testdata/planning_returns_2025.csv")
	x, _ := os.ReadFile("../testdata/planning_returns_2025.xlsx")
	want := decode(t, upload(t, h, "r.csv", c))
	w := upload(t, h, "R.XLSX", x)
	got := decode(t, w)
	if w.Code != 200 || got.Kind != "xlsx" || len(got.Tables) != 1 || got.Tables[0].Name != "Returns 2025" || got.Note != "" {
		t.Fatalf("%d %+v", w.Code, got.Error)
	}
	if !reflect.DeepEqual(got.Tables[0].Rows, want.Tables[0].Rows) {
		t.Error("the Excel cells differ from the CSV cells")
	}
}

func TestReadExcelRefusals(t *testing.T) {
	for _, c := range []struct {
		name, data string
		code       int
		says       string
	}{
		{"old.xls", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1rest", 422, "password"},
		{"locked.xlsx", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1rest", 422, "password"},
		{"renamed.xls", "a,b,c\n1,2,3\n", 415, "not an Excel workbook"},
		{"cut.xlsx", "PK\x03\x04", 422, "damaged"},
	} {
		w := upload(t, testHandler(t, ""), c.name, []byte(c.data))
		if e := decode(t, w).Error; w.Code != c.code || !strings.Contains(e, c.says) {
			t.Errorf("%s: %d %q", c.name, w.Code, e)
		}
	}
}
