package main

import (
	"os"
	"strings"
	"testing"
)

// The committed page must still be one that rewrite can adapt.
func TestRewriteCommittedPage(t *testing.T) {
	page, err := os.ReadFile("../../web/static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	got, err := rewrite(string(page), "abc")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`src="./wasm/loader.js?v=abc"`, `connect-src 'self';`, `'sha256-`, `id="checker-status"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Index(got, "loader.js") > strings.Index(got, `type="module"`) {
		t.Error("the loader must run before the UI")
	}
	if strings.Contains(got, `src="/`) || strings.Contains(got, `href="/`) {
		t.Error("absolute path: the site would break under a subfolder")
	}
	if _, err := rewrite("<html></html>", "abc"); err == nil {
		t.Error("an unknown page must be refused")
	}
}
