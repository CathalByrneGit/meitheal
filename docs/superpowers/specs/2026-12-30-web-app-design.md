# meitheal web app: design

Status: awaiting approval. Date: 2026-12-30.

## Intent

A data provider should be able to check a statistical return in a browser before delivering it: drop in a table (or a scan of one), see every number the tool read, repaired or inferred, fix what is wrong, and export only when nothing is in error. It is the review step that `meitheal returns` already implies, for people who will not use a command line.

It follows the pattern of ocrkit and the kenn-io tools: one local Go binary that serves its own Svelte 5 interface built with `kit-ui`. Irish planning is the first package; the app is generic over packages.

## Goals

1. `meitheal serve` starts a local server and the page works with no network.
2. Load a package (built-in planning, or one or more directories given on the command line), then a table: CSV, or an image or PDF read through `ocrkit` when it is on `PATH`.
3. Show the table as read: each cell marked ok, blank, repaired, inferred or unreadable, with the reason.
4. Show how headings were mapped. Fuzzy mappings are marked "please confirm", and a person can confirm or choose a different column.
5. Edit any cell, row label or heading mapping. Every edit re-runs the whole check, so the issue list is always current.
6. Export the checked records as JSONL and a cleaned CSV, only while there are no errors.
7. Show what the package checks and what it deliberately does not (`notChecked`).

## Non-goals

- Accounts, hosting, multi-user use, or any storage: nothing is written to disk except a short-lived temporary file for an OCR run. (Local-only confirmed by the user.)
- Editing or creating packages in the browser (later; v1 loads them from directories).
- Excel files, tables split across pages, multi-level headers.
- Submitting to a receiving body.
- Reading free-form application documents (parked).

## Anti-goals

- A change the user cannot see. Anything the tool alters is marked and explained.
- Data leaving the machine, including by a request from another website.
- Needing Node to run `go build`, or any third-party Go dependency.

## Constraints

- Go side: standard library only, `net/http` ServeMux, `embed`. Go 1.26.
- Frontend: Svelte 5 and `kit-ui` (Apache-2.0, pinned to a git commit as ocrkit does), built by Vite, with the built files committed under `web/static` so a plain `go build` works.
- Node 24 and npm are present on the dev machine; they are needed only to change the UI.
- The repo's rules still hold: a missing number is not zero; repairs are flagged; nothing guessed.

## Approaches considered

| | Chosen? | Trade-off |
|---|---|---|
| A. Svelte 5 plus `kit-ui`, built output committed (kenn pattern) | **Yes, chosen by the user** | Matches ocrkit and the kenn tools and gives ready-made components; adds a build-time npm tree and a young pinned dependency |
| B. Plain embedded HTML and JavaScript | No | No build step, but every component is hand-written and the look differs |

## Design

### Architecture

```mermaid
flowchart LR
    B[Browser: Svelte + kit-ui] -- JSON --> S[meitheal serve<br/>net/http, 127.0.0.1]
    S --> R[returns.Parse<br/>+ package]
    S -- fixed args, temp file --> O[ocrkit csv -what tables]
    O -- CSV rows --> S
```

The server is stateless. The browser keeps the grid of raw strings; each edit sends the grid back and the server returns the annotated result. This keeps the server trivial and nothing stored.

### Engine changes (before any UI)

`returns.Parse` today returns records, issues and the column map. The review table needs per-cell state, so:

- `Result.Rows []RowResult`: one per input row below the header, with `Label` (raw), `Entity` (canonical, or empty), `Total`, and `Cells []CellResult`.
- `CellResult`: `Raw`, `Key` (canonical column key, or empty), `Status` (`ok`, `blank`, `repaired`, `inferred`, `unreadable`), `Value` (pointer; nil if not read) and `Note`.
- `Result.Headings []HeadingResult`: `Raw`, `Code`, `Key`, `Fuzzy`, `Score`, `Pinned`.
- `Options.Pin map[int]string`: column index to a column code, overriding the mapping and counting as confirmed. A pinned heading raises no fuzzy warning.
- Existing behaviour and tests do not change; records and issues stay as they are.

### HTTP API

All JSON except upload and export. Bound to `127.0.0.1` only (default `:8080`, `-addr` to change, and non-loopback addresses are refused).

| Route | Purpose |
|---|---|
| `GET /api/info` | Version, whether `ocrkit` was found and where, list of packages |
| `GET /api/packages/{id}` | Package detail: columns, constraints, `notChecked`, entities |
| `POST /api/read` | Multipart file plus `kind`: CSV is parsed to rows; an image or PDF goes through `ocrkit`. Returns `{rows, tables, note}` |
| `POST /api/check` | Body `{package, rows, period, pin}`; returns the annotated result: headings, rows with cells, records, issues, `errors`, `warnings` |
| `POST /api/export` | Same body plus `format` (`jsonl` or `csv`); refused with 409 while errors remain |

Upload limit 64 MB. Errors are JSON `{error}` with a plain message.

### Reading a scan

`POST /api/read` for an image or PDF writes the upload to a private temporary file (mode 0600, in its own new directory), runs `ocrkit csv -what tables -model pleias-document -table N <path>` for N = 0, 1, 2 … (ocrkit's `-table` is 0-based) with fixed arguments and no shell, stopping at the first empty result or at 8 tables, reads each CSV, and deletes the directory. It returns every table found; the UI opens the first with at least three recognised headings, and the user can switch. If `ocrkit` is not on `PATH` the UI says so and offers CSV only. Default model `pleias-document` (100% on the test tables); the model is a setting, as are the layout flag.

### Security

- Bind loopback only. Reject requests whose `Host` is not the listening address (guards against DNS rebinding).
- Reject state-changing requests whose `Origin` is present and not the server's own origin (another website cannot post to it).
- No cookies, no CORS headers.
- Treat uploads as untrusted: size limit, `Content-Type` is not trusted, temporary files private and removed, no path from the client is ever used.
- No telemetry and no outbound requests.

### Interface

One screen, three areas, in the style of kit-ui:

```
┌ meitheal   [package: planning-returns ▾]  [period 2025]  [Open file…]   ☀ ┐
│ Headings (21 mapped, 1 to confirm)            ┌ Issues (0 errors, 2 warn) ┐ │
│ [Planning Authority ✓][Dwellings rec ✓]…       │ ⚠ row 7  46o → 460        │ │
│ [Dwelings ≈ dwellings 0.97 · Confirm]          │ ⚠ Mayo   …                │ │
│ ┌────────────┬─────┬─────┬─────┐               └───────────────────────────┘ │
│ │ Authority  │ Dw. │ Com.│ …   │   cells coloured by state; click to edit   │
│ │ Carlow     │ 159 │ 15  │     │   drawer shows raw text, reading, reason   │
│ └────────────┴─────┴─────┴─────┘                                            │
│ [Export JSONL] [Export CSV]   (disabled while errors remain)                 │
└─────────────────────────────────────────────────────────────────────────────┘
```

- Cell states use text and an icon as well as colour (not colour alone).
- The package tab lists the columns, the constraints with their severity, and the checks deliberately not made with their reasons.
- Light and dark themes via `kit-ui`'s theme toggle.
- Components expected: `TopBar`, `ThemeToggle`, `Chip`, `DetailDrawer`, `ConfirmDialog`, `EmptyState`, `Button`. Components that pull in the syntax highlighter are avoided so the bundle stays small.

### Packaging

- `web/` holds `server.go`, the handlers and `//go:embed static`; `web/ui/` holds the Svelte source; `web/static/` holds committed build output.
- `make ui` runs `npm ci --ignore-scripts`, type-check and build. `make build` and `go build` never need Node.
- `NOTICE` records `kit-ui` (Apache-2.0) and any other npm package that ends up in the bundle, with its licence.
- The docs are updated: the dependency statement becomes "no third-party Go dependencies; the UI is built with npm, and the built files are committed".

### Testing

- Go: engine tests for `Rows`, `Headings` and `Pin`; `httptest` tests for each route, for the Host and Origin checks, the 409 on export with errors, the size limit, and the OCR route with a fake `ocrkit` script.
- Frontend: `svelte-check` in `make ui`; unit tests for the small logic modules (cell-state mapping, request building).
- End to end: build the binary, start it, and drive the real page in a browser with the 2025 table, a table with a look-alike digit, a fuzzy heading, and a scan read through `ocrkit`, checking each state is visible. Screenshots are kept in the docs.

## Left to the builder

Component choice within kit-ui, exact colours and spacing, the file layout inside `web/ui/src`, the request and response field names beyond those above.

## Calls I made (change any)

1. v1 loads extra packages from `-pkg dir` flags, not from the browser.
2. The server is stateless; the grid lives in the browser.
3. Export is refused while any error remains; warnings do not block.
4. CSV and ocrkit-read images or PDF only; no Excel.
5. Port 8080 default and loopback only, as ocrkit does.
6. Confirming a fuzzy heading pins it for the session only; it is not written back to the package.
7. Tables are read one at a time with `-table N`, so no separator parsing is needed (verified that the flag exists; its exact output on a page with several tables is not yet tested).
8. Requests are accepted for `127.0.0.1:<port>` and `localhost:<port>` hosts only.
9. The cleaned CSV uses the canonical column keys as headings and the package's entity names.
