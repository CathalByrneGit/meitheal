# Developer guide

← [Back to index](index.md)

Build, test and extend `meitheal`, and fix it when it misbehaves.

---

## Prerequisites and dependencies

**Go dependencies: none.** `go.mod` has no `require` lines and there is no `go.sum`. Only the Go standard library is used (`embed`, `encoding/json`, `encoding/csv`, `net/http`, `regexp`, `io/fs`, `flag` and similar), so the binary builds offline and is a single static file.

**The web UI is built with npm, and the built files are committed.** `web/ui` (Svelte 5 and [kit-ui](https://github.com/kenn-io/kit-ui)) compiles into `web/static`, which the binary embeds. You need Node only to change the UI; `go build` never runs it. The licences of what is bundled are in `NOTICE` and `web/ui/public/THIRD-PARTY-LICENSES.txt`.

| Needed for | Tool | Notes |
|---|---|---|
| Build and test | Go 1.26 or later (`go 1.26` in `go.mod`) | Tested with 1.27.5 |
| `fetch`, `sample` | Network access to `services.arcgis.com` | Nothing else uses the network |
| OCR of scanned tables | [ocrkit](https://github.com/CathalByrneGit/ocrkit) binary, MIT | A separate program on `PATH`. Needs Go 1.27.5 to build from source |
| Changing the web UI | Node 24 and npm | `make ui`. `kit-ui` is fetched from GitHub over SSH (`github:` dependency, pinned to a commit) |
| `tools/e2e` browser check | Node 24 and Chrome | Headless Chrome driven over the DevTools protocol; no npm packages |
| `tools/*.py` benchmarks | Python 3, standard library only | Investigation scripts, not part of the product |

### Models and licences

| Item | Licence | Note |
|---|---|---|
| NPAD data | CC-BY 4.0 | Attribute NPAD |
| Department returns table | CC-BY-SA 4.0 | Share-alike; applies to adaptations of that table |
| ocrkit | MIT | |
| Pleias-OCR models | MIT | |
| Myna models | Apache-2.0 | |
| `ocria-nano-document` | Restricted model licence | **Do not use** until the licence is confirmed |

The code is MIT (`LICENSE`). The data in `testdata/` is not covered by it: it keeps the licences above, so keep the attribution when redistributing.

## Build and run

```bash
go build -o meitheal ./cmd/meitheal
./meitheal returns -in testdata/planning_returns_2025.csv -period 2025 > out.jsonl
./meitheal serve        # the web app: see web-app.md
```

| `make` target | Does |
|---|---|
| `make build` | Static binary to `bin/meitheal` |
| `make test` | `go vet ./...` and `go test -race ./...` |
| `make site` | The [browser version](browser-version.md) as static files in `site/` (not committed) |
| `make ui` | `npm ci`, type-check, unit tests and build of `web/ui` into `web/static` (commit the result) |

If your system Go is older than the module requires, point `GOROOT` at a newer one and set `GOTOOLCHAIN=local`.

## Testing

```bash
go vet ./... && go test -race ./...
npm test --prefix web/ui      # the UI's pure logic (vitest)
```

| Package | What the tests prove |
|---|---|
| `vocab` | Every vocabulary loads and compiles (`TestAllVocabulariesLoad`); sample labels map to the expected codes (`TestNormalise`) |
| `model` | Struct and JSON Schema agree; enums match vocabularies; `Validate` and `MakeID` behave |
| `npad` | The 1,350 real records in `testdata/npad_sample.jsonl` convert with 0 errors |
| `pack` | Package loading and refusal reasons; entity resolution; Jaro-Winkler reference values; fuzzy accuracy on real headings |
| `web` | Every API route; Host and Origin checks; the export 409; CSV quirks; ocrkit missing, failing, timing out and cleaned up (with a fake `ocrkit` script); the 64 MB limit |
| `xlsx` | The real table reads the same from Excel as from CSV; dates, percentages, errors and uncalculated formulas never look like counts; damaged, encrypted and oversized files are refused; two fuzz tests |
| `returns` | The real table parses with 0 errors; wrong sums are errors; repairs and inference are flagged; a non-planning package works with the same engine |

Fixtures: `testdata/npad_sample.jsonl` (raw), `testdata/canonical_sample.jsonl` (converted), `testdata/planning_returns_2025.csv` (known-answer table) and the same table as `.xlsx`. Regenerate the first two with `meitheal sample` at nine offsets and `meitheal convert`; do not edit them by hand.

## Writing a new package

1. Copy `packages/planning-returns/` to a new directory.
2. Edit `headings.json`: list the columns with `description` and `aliases`. Add `rules` only for headings similarity gets wrong.
3. Edit `entities.json` with the known row names.
4. Edit `manifest.json`: constraints that your **real, known-good data** satisfies. Put plausible rules the data breaks under `notChecked` with the reason.
5. `meitheal package check ./my-package`, then `meitheal package show ./my-package`.
6. Run a known-good table through `meitheal returns -pkg ./my-package`. A good package gives 0 errors.
7. Read every `header` warning. Add an alias or rule for each fuzzy mapping you accept.

Full format: [Interfaces](interfaces.md#package-file-format) and [packages/README.md](../packages/README.md).

## Changing key parameters

| To change | Edit | Then |
|---|---|---|
| A vocabulary mapping | `vocab/data/<Field>.json` (order matters, first match wins) | `go test ./...`, `meitheal drift`, regenerate schemas |
| The canonical record | `model/model.go` | Bump `model.Version`; regenerate both schema files; update [Interfaces](interfaces.md) |
| Fuzzy strictness | `fuzzy` in a package manifest | Re-run the heading accuracy test |
| The built-in planning package | `packages/planning-returns/*.json` | Rebuild; the files are embedded |

## Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `address ... is not loopback` | `serve -addr` is not 127.0.0.1, ::1 or localhost | Use a loopback address; the server is local by design |
| Browser shows `host not allowed` | Opened by another name or port than the server's | Use `http://127.0.0.1:<port>` or `http://localhost:<port>` |
| The page says `CSV only: ocrkit not found` | `ocrkit` is not on `PATH` | Start with `-ocrkit /path/to/ocrkit` |
| `ocrkit failed: ...` when opening a scan | ocrkit could not read it, or a model is missing | Run the message's ocrkit command yourself; `ocrkit models pull pleias-document` |
| `npm ci` cannot fetch `kit-ui` | The dependency is a `github:` URL fetched over SSH | Set up SSH access to GitHub, or change `web/ui/package.json` to an `https` URL |
| `no header row found: expected at least 3 recognisable column headings in the first 12 rows` | Headings do not map, or the header is below row 12 | Add aliases or rules to `headings.json`; trim title rows |
| `row not recognised as a known <entity>` warning, record missing | Entity name not in `entities.json` | Add the name or an alias |
| `heading ... mapped ... by similarity ... please confirm` | Fuzzy match used | Confirm it, then add an alias so it becomes certain |
| Error: a sum does not add up | Real data error, or a misread number | Check the source row; two unreadable cells in one group cannot be inferred |
| Warning: `inferred N from ...` | One cell was unreadable | Check the cell against the source |
| `package ... refused` on load | Manifest invalid | The message names the cause; fix it and run `package check` |
| OCR output has no table | Default layout does not find tables | Use `-model pleias-document`, or add `-layout pleias` |
| ocrkit rejects `planning-application.schema.json` | `x-personal-data` is unknown to its parser | Use `planning-application.ocrkit.schema.json` |
| `go: go.mod requires go >= ...` | Older toolchain | Use a newer Go, `GOTOOLCHAIN=local` |
| Counts in `REPORT.md` look stale | NPAD changed since `fetch` | `meitheal fetch && meitheal drift` |

## Rules of the project

- Build only rules the real data satisfies.
- Repairs are flagged, never silent.
- A missing number is not zero.
- Unmatched labels stay unmapped; nothing is guessed.
- Treat downloaded documents as untrusted data.

## Project structure

```
meitheal/
├── cmd/meitheal/        CLI entry point (main.go)
├── vocab/                 vocabulary loader; data/*.json = canonical codes + ordered rules
├── model/                 Application record, Validate, JSON Schema generator
├── npad/                  NPAD client and converter to the canonical record
├── drift/                 drift analysis; writes REPORT.md and crosswalks/
├── pack/                  package loader, entity resolution, Jaro-Winkler heading matching
├── packages/              embed.go + planning-returns/ (manifest, headings, entities); README.md
├── returns/               table engine: header, numbers, repair, inference, constraints, schema, per-cell results
├── cmd/meitheal-wasm/     the same API compiled to WebAssembly for the browser version
├── web/                   `serve`: JSON API (server.go, check.go, export.go, read.go) and the UI
│   ├── wasm/              loader.js and worker.js: run the API in the page (browser version)
│   ├── ui/                Svelte 5 + kit-ui source (npm); public/ holds the licence texts
│   └── static/            committed build output, embedded in the binary
├── testdata/              real NPAD sample, canonical form, Department returns table
├── tools/                 investigation scripts (OCR benchmarks, Python) e2e/ (browser check, Node) and pages/ (builds the browser version)
├── Makefile               build, test, ui
├── NOTICE                 third-party licences
├── data/                  fetched label counts; My downloads/ = parked raw-application PDFs
├── crosswalks/            generated raw-label to code tables
├── docs/                  these pages, and the OCR model selection write-up
├── REPORT.md              generated drift report
├── planning-application.schema.json         generated
└── planning-application.ocrkit.schema.json  generated, for ocrkit
```

## Not built yet

| Item | Why |
|---|---|
| Extraction of raw application forms | Parked; needs per-document schemas with labels from real forms |
| A package drafted from a sample table | Wants real examples (for instance agricultural accounts) first |
| Tests on a real iPlan, APAS or Odyssey export | None available |
| Planner review of vocabularies and rules | Required before anyone relies on them |

---

← [Back to index](index.md)
