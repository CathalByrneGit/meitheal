// Command pages builds the browser version of meitheal as a folder of static
// files, for GitHub Pages or any other static host:
//
//	go run ./tools/pages -out site
//
// It takes the committed web UI (web/static), adds the API compiled to
// WebAssembly (cmd/meitheal-wasm), and points the page at it. All paths in the
// result are relative, so it works under any folder of a site.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	out := flag.String("out", "site", "folder to create; it must not exist or be empty")
	flag.Parse()
	if err := build(*out); err != nil {
		fmt.Fprintln(os.Stderr, "pages:", err)
		os.Exit(1)
	}
}

func build(out string) error {
	if old, err := os.ReadDir(out); err == nil && len(old) > 0 {
		return fmt.Errorf("%s is not empty: remove it first", out)
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return fmt.Errorf("go env GOROOT: %w", err)
	}
	root := strings.TrimSpace(string(goroot))

	tmp, err := os.MkdirTemp("", "meitheal-pages-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "meitheal.wasm")
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "./cmd/meitheal-wasm")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("building the WebAssembly: %w", err)
	}

	if err := os.CopyFS(out, os.DirFS("web/static")); err != nil {
		return err
	}
	dir := filepath.Join(out, "wasm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// One version for the whole set: wasm_exec.js only works with a .wasm from
	// the same Go release, so the browser must never mix a cached old one in.
	version := sha256.New()
	for _, f := range []struct{ name, from string }{
		{"loader.js", "web/wasm/loader.js"},
		{"worker.js", "web/wasm/worker.js"},
		{"wasm_exec.js", filepath.Join(root, "lib/wasm/wasm_exec.js")},
		{"meitheal.wasm.gz", bin},
	} {
		data, err := os.ReadFile(f.from)
		if err != nil {
			return err
		}
		version.Write(data)
		if strings.HasSuffix(f.name, ".gz") {
			raw := len(data)
			// Compressed here because a static host may not do it.
			if data, err = gz(data); err != nil {
				return err
			}
			fmt.Printf("%s: %.1f MB, %.1f MB unpacked\n", f.name, float64(len(data))/1e6, float64(raw)/1e6)
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), data, 0o644); err != nil {
			return err
		}
	}
	// wasm_exec.js and the Go runtime are BSD-licensed. Some packaged toolchains
	// leave the file out.
	if lic, err := os.ReadFile(filepath.Join(root, "LICENSE")); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "GO-LICENSE.txt"), lic, 0o644); err != nil {
			return err
		}
	}

	index := filepath.Join(out, "index.html")
	page, err := os.ReadFile(index)
	if err != nil {
		return err
	}
	text, err := rewrite(string(page), hex.EncodeToString(version.Sum(nil))[:12])
	if err != nil {
		return err
	}
	return os.WriteFile(index, []byte(text), 0o644)
}

func gz(data []byte) ([]byte, error) {
	var b bytes.Buffer
	w, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	w.Write(data)
	err = w.Close()
	return b.Bytes(), err
}

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

const (
	headExtra = `
    <meta http-equiv="Content-Security-Policy" content="%s" />
    <meta name="description" content="Check a statistical return in your browser. The file is not uploaded." />
    <link rel="icon" href="data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16'%%3E%%3Cpath d='M8 1l7 7-7 7-7-7z' fill='%%232563eb'/%%3E%%3C/svg%%3E" />
    <style>
      #checker-status { padding: 8px 16px; font: 14px/1.4 system-ui, sans-serif; background: #e8f0fe; color: #12305e; }
      #checker-status.failed { background: #fdecea; color: #7a1610; }
      #checker-status[hidden] { display: none; }
    </style>
    <script src="./wasm/loader.js?v=%s"></script>`
	bodyExtra = `
    <div id="checker-status" role="status">Loading the checker…</div>
    <noscript>This page needs JavaScript.</noscript>`
)

// rewrite adds the loader, a loading message and a content security policy to
// the built page. The policy is what holds the page to "your file is not
// uploaded": it may only connect to the site it came from, and a static site
// has nothing that accepts a file.
func rewrite(page, version string) (string, error) {
	const charset, body = `<meta charset="UTF-8" />`, `<body>`
	if strings.Count(page, charset) != 1 || strings.Count(page, body) != 1 {
		return "", errors.New("web/static/index.html does not look as expected: update tools/pages")
	}
	scripts := "'self' 'wasm-unsafe-eval'"
	for _, m := range inlineScript.FindAllStringSubmatch(page, -1) {
		sum := sha256.Sum256([]byte(m[1]))
		scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	policy := "default-src 'none'; script-src " + scripts +
		"; worker-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'"
	page = strings.Replace(page, charset, charset+fmt.Sprintf(headExtra, policy, version), 1)
	return strings.Replace(page, body, body+bodyExtra, 1), nil
}
