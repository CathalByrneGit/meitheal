package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
)

func testHandler(t *testing.T, ocr string) http.Handler {
	t.Helper()
	p, err := packages.Planning()
	if err != nil {
		t.Fatal(err)
	}
	h, err := Handler(Config{Addr: "127.0.0.1:8080", Packages: []*pack.Package{p}, OCRKit: ocr, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func do(h http.Handler, method, path, host, origin, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestInfoListsPackages(t *testing.T) {
	w := do(testHandler(t, "/usr/bin/ocrkit"), "GET", "/api/info", "127.0.0.1:8080", "", "")
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var info struct {
		Version  string                                            `json:"version"`
		OCRKit   string                                            `json:"ocrkit"`
		Packages []struct{ ID, Name, Version, Description string } `json:"packages"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Version != "test" || info.OCRKit != "/usr/bin/ocrkit" || len(info.Packages) != 1 || info.Packages[0].ID != "planning-returns" || info.Packages[0].Description == "" {
		t.Fatalf("%+v", info)
	}
}

func TestGuardHost(t *testing.T) {
	h := testHandler(t, "")
	for host, want := range map[string]int{
		"127.0.0.1:8080": 200, "localhost:8080": 200, "LOCALHOST:8080": 200, "localhost.:8080": 200,
		"localhost.evil.com:8080": 403, "evil.com": 403, "127.0.0.1:9999": 403, "": 403, "[::1]:8080": 403,
	} {
		if got := do(h, "GET", "/api/info", host, "", "").Code; got != want {
			t.Errorf("Host %q: status %d, want %d", host, got, want)
		}
	}
}

func TestGuardOrigin(t *testing.T) {
	h := testHandler(t, "")
	for origin, want := range map[string]int{
		"": 405, "http://127.0.0.1:8080": 405, "http://localhost:8080": 405, // passes the guard; the route is GET-only
		"http://evil.com": 403, "null": 403, "http://127.0.0.1:9999": 403,
	} {
		if got := do(h, "POST", "/api/info", "127.0.0.1:8080", origin, "{").Code; got != want {
			t.Errorf("Origin %q: status %d, want %d", origin, got, want)
		}
	}
}

func TestServeRefusesNonLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8080", "192.168.1.5:8080", ":8080", "example.com:8080"} {
		if err := Serve(context.Background(), Config{Addr: addr}); err == nil || !strings.Contains(err.Error(), "loopback") {
			t.Errorf("%q: err = %v", addr, err)
		}
	}
}

func TestHandlerNeedsPackagesWithUniqueIDs(t *testing.T) {
	if _, err := Handler(Config{Addr: "127.0.0.1:8080"}); err == nil {
		t.Error("no packages must be an error")
	}
	p, _ := packages.Planning()
	if _, err := Handler(Config{Addr: "127.0.0.1:8080", Packages: []*pack.Package{p, p}}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("duplicate ids: %v", err)
	}
}

func TestStaticIndexServed(t *testing.T) {
	w := do(testHandler(t, ""), "GET", "/", "127.0.0.1:8080", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `<div id="app"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
