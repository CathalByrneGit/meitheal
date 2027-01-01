# Browser version

← [Back to index](index.md)

The [web app](web-app.md) as a plain web page, for people who cannot install software: **<https://cathalbyrnegit.github.io/meitheal/>**. Open it, drop in a CSV, fix what is flagged, and export. The Go code that `meitheal serve` runs is compiled to WebAssembly and runs inside the page, so the checks are the same.

---

## What works

| | Browser version | `meitheal serve` |
|---|---|---|
| CSV files: check, edit, undo, confirm headings | yes | yes |
| Export CSV and JSONL, download as edited | yes | yes |
| Built-in `planning-returns` package | yes | yes |
| Your own package (`-pkg`) | no | yes |
| Photos, scans and PDFs | no: ocrkit is a separate program | yes, with ocrkit |
| Excel files (`.xlsx`) | no: save as CSV UTF-8 first | no |

The first visit downloads about 2.4 MB for the checker, and about 0.2 MB for the page. It needs a current browser with WebAssembly allowed. If the checker cannot start, the page says so and gives the reason.

## Where your file goes

Nowhere: it is read and checked in the browser's memory and is not uploaded. The page's content security policy lets it connect only to the site it was loaded from, which is a set of static files. The worker that reads the table gives up its network functions before it sees any file. Edits are not saved anywhere either: closing the tab discards them, so use *Download as edited*. As with any website, GitHub sees that the page was visited.

## Build it yourself

```bash
make site                                    # or: go run ./tools/pages -out site
python3 -m http.server -d site 8000          # then open http://localhost:8000
```

It needs Go and nothing else. The result is a folder of static files with relative paths, so any web server or intranet folder served over HTTP can host it. Opening `index.html` from disk does not work, because browsers do not run workers from `file:` pages.

## How it works

| Part | Role |
|---|---|
| `cmd/meitheal-wasm` | Compiles the handler in `web/` for the browser and offers it as one JavaScript function |
| `web/call.go` | Runs a request through that handler in memory. The Host and Origin checks of `meitheal serve` are unchanged |
| `web/wasm/worker.js` | Loads the WebAssembly in a Web Worker, so the page stays responsive |
| `web/wasm/loader.js` | Passes the UI's `/api/` calls to the worker instead of the network, and shows loading and failure messages |
| `tools/pages` | Puts the site together from the above, the committed UI in `web/static`, and `wasm_exec.js` from the Go toolchain in use |
| `.github/workflows/pages.yml` | Tests and builds on pull requests; also publishes on pushes to `main` |

Publishing needs one setting, made once: **Settings > Pages > Source: GitHub Actions**.

---

← [Back to index](index.md) | [Web app](web-app.md)
