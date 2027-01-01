# meitheal

*Meitheal* (Irish): neighbours pooling their labour to get a job done.

A tool for data providers and receivers to get statistical returns right together. Give it a table, whether an Excel file, a CSV, a PDF or a scan, and a **package** (a few JSON files describing the return), and it maps the columns, reads and repairs the numbers, checks the rules, and flags everything a person should look at before delivery. One static Go binary, no third-party dependencies.

**Irish planning is the first package**, and it is covered in detail in [docs/irish-planning.md](docs/irish-planning.md): the national planning database, the vocabulary drift across the 31 authorities, and the Department's planning-applications return.

## What it does

| Step | Behaviour |
|---|---|
| Map headings | Explicit rules first, then similarity (Jaro-Winkler); every fuzzy match is flagged for confirmation |
| Resolve rows | Exact, prefix, then close spelling, to a list of known entities |
| Read numbers | Digits and thousands separators; look-alike letters (`46o`) repaired and flagged; blank is not zero |
| Check rules | Declared in the package: non-negative, sums, less-or-equal; each an error or a warning |
| Recover | One unreadable cell in a group is inferred from its total, and flagged. Two or more are errors; nothing is guessed |
| Report | Records as JSONL, issues on stderr, exit 1 on errors |

Nothing is changed silently. Rules come from real, known-good data, and checks that real data breaks are recorded as deliberately not made.

## Try it in a browser

**<https://cathalbyrnegit.github.io/meitheal/>**: open the page, drop in an Excel or CSV file, and get it checked. Nothing is installed and the file is not uploaded; the same Go code runs inside the page as WebAssembly. It reads Excel (`.xlsx`) and CSV files, but not scans or PDFs. See [docs/browser-version.md](docs/browser-version.md).

## Use

    go build -o meitheal ./cmd/meitheal
    ./meitheal serve                                              # the web app on http://127.0.0.1:8080
    ./meitheal package show                                      # what the built-in package checks, and what it does not
    ./meitheal returns -in table.csv -period 2025 > out.jsonl     # a return table -> checked records
    ./meitheal returns -in return.xlsx -sheet "2025"              # Excel works too; -sheet if several have a table
    ./meitheal returns -pkg ./my-package -in table.csv            # any package
    ./meitheal package check ./my-package                         # validate your own package
    ocrkit csv -what tables -model pleias-document scan.png | ./meitheal returns -period 2025

The Irish planning application tools:

    ./meitheal schema > planning-application.schema.json          # JSON Schema (-ocrkit for ocrkit's parser)
    ./meitheal normalise Decision "Grant Permission" "GRANT PERMISSION & REFUSE PERMISSION"
    ./meitheal fetch && ./meitheal drift                           # REPORT.md and crosswalks/
    ./meitheal sample -n 100 | ./meitheal convert | ./meitheal validate

Scanned tables are read by [ocrkit](https://github.com/CathalByrneGit/ocrkit) (MIT), a separate CPU-only binary.

## Write your own package

A package is three JSON files: `manifest.json` (measures, constraints, fuzzy settings), `headings.json` (columns, aliases, optional rules) and `entities.json` (known rows). A package author can list aliases and write no regexes. See [packages/README.md](packages/README.md).

## Layout

| Path | Role |
|---|---|
| `pack/`, `packages/` | Package loader and validator; `packages/planning-returns` is the built-in example |
| `xlsx/` | Reads Excel workbooks with the standard library |
| `returns/` | The table engine, generic over a package |
| `vocab/` | Controlled vocabularies: canonical codes and ordered rules mapping raw labels |
| `model/`, `npad/`, `drift/` | Irish planning: canonical `Application`, NPAD client, drift analysis |
| `web/` | `meitheal serve`: the local web app (JSON API in Go; Svelte 5 + kit-ui UI in `web/ui`, built output committed in `web/static`) |
| `testdata/` | 1,350 real NPAD records and the real 2025 returns table |
| `docs/` | Documentation, starting at [docs/index.md](docs/index.md) |

## Status and limits (read before relying on it)

- Rules and mappings are **first drafts that no domain expert has reviewed**.
- Everything has been tested on published data. Nothing has been tested on a real submission from a source system.
- One table shape: a header row, one row per entity, numeric cells.
- Table OCR is tested end to end on the planning table; extracting fields from free-form documents is unreliable and parked.
- Code: MIT (`LICENSE`). Data in `testdata/` keeps its own licences (NPAD CC-BY 4.0; the returns table CC-BY-SA 4.0); see [docs/developer-guide.md](docs/developer-guide.md#models-and-licences).

More: [docs/irish-planning.md](docs/irish-planning.md#what-this-does-not-show).
