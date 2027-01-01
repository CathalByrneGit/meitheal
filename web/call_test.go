package web

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
)

func browserHandler(t *testing.T) http.Handler {
	t.Helper()
	p, err := packages.Planning()
	if err != nil {
		t.Fatal(err)
	}
	h, err := Handler(Config{Packages: []*pack.Package{p}, Version: "test", Browser: true})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func callRead(h http.Handler, name string, data []byte) (int, readOut) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	code, _, body := Call(h, "POST", "/api/read", mw.FormDataContentType(), buf.Bytes())
	var o readOut
	json.Unmarshal(body, &o)
	return code, o
}

// The in-memory route must answer exactly as the server does.
func TestCallMatchesServer(t *testing.T) {
	data, err := os.ReadFile("../testdata/planning_returns_2025.csv")
	if err != nil {
		t.Fatal(err)
	}
	h, srv := browserHandler(t), testHandler(t, "")
	code, o := callRead(h, "r.csv", data)
	if code != 200 || len(o.Tables) != 1 {
		t.Fatalf("read: %d %+v", code, o)
	}
	rows := o.Tables[0].Rows
	for _, broken := range []bool{false, true} {
		if broken {
			rows[1][2] = "9999" // Carlow dwellings: the sum no longer adds up
		}
		for _, ep := range []struct{ path, format string }{{"/api/check", ""}, {"/api/export", "csv"}, {"/api/export", "jsonl"}} {
			body, _ := json.Marshal(checkRequest{Package: "planning-returns", Rows: rows, Period: "2025", Format: ep.format})
			want := do(srv, "POST", ep.path, "127.0.0.1:8080", "", string(body))
			code, hdr, got := Call(h, "POST", ep.path, "application/json", body)
			if code != want.Code || !bytes.Equal(got, want.Body.Bytes()) {
				t.Errorf("broken=%v %s %s: status %d, want %d; bodies equal: %v", broken, ep.path, ep.format, code, want.Code, bytes.Equal(got, want.Body.Bytes()))
			}
			for _, k := range []string{"Content-Type", "Content-Disposition"} {
				if hdr.Get(k) != want.Header().Get(k) {
					t.Errorf("%s %s: %s = %q, want %q", ep.path, ep.format, k, hdr.Get(k), want.Header().Get(k))
				}
			}
			if broken && ep.format != "" && code != 409 {
				t.Errorf("export of a broken table: %d, want 409", code)
			}
		}
	}
}

func TestBrowserInfo(t *testing.T) {
	_, _, body := Call(browserHandler(t), "GET", "/api/info", "", nil)
	if !strings.Contains(string(body), `"browser":true`) {
		t.Errorf("browser build: %s", body)
	}
	if w := do(testHandler(t, ""), "GET", "/api/info", "127.0.0.1:8080", "", ""); strings.Contains(w.Body.String(), "browser") {
		t.Errorf("server: %s", w.Body)
	}
}

// What a browser cannot do is refused with a message that says what to do.
func TestBrowserReadRefusals(t *testing.T) {
	h := browserHandler(t)
	if code, o := callRead(h, "scan.png", pngBytes()); code != 501 || !strings.Contains(o.Error, "browser version") {
		t.Errorf("scan: %d %q", code, o.Error)
	}
	if code, o := callRead(h, "return.ods", []byte("PK\x03\x04")); code != 415 || !strings.Contains(o.Error, ".xlsx and .csv") {
		t.Errorf("ods: %d %q", code, o.Error)
	}
}

func TestCallContainsPanics(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("partial"))
		panic("boom")
	})
	code, _, body := Call(h, "GET", "/", "", nil)
	if code != 500 || !strings.Contains(string(body), `"error":"internal error: boom"`) {
		t.Errorf("%d %s", code, body)
	}
}

// An Excel file opens in the browser version as it does on the server.
func TestBrowserReadExcel(t *testing.T) {
	data, err := os.ReadFile("../testdata/planning_returns_2025.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	code, o := callRead(browserHandler(t), "r.xlsx", data)
	if code != 200 || o.Kind != "xlsx" || len(o.Tables) != 1 || len(o.Tables[0].Rows) != 33 {
		t.Errorf("%d %q %d tables", code, o.Error, len(o.Tables))
	}
}
