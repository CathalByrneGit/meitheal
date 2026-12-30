# Architecture overview

← [Back to index](index.md)

Two pipelines share one binary and one vocabulary mechanism. Both end the same way: flagged output a person reviews before anything is delivered.

---

## Pipeline 1: Applications

Produces the canonical `model.Application` record, the JSON Schema, and the drift evidence.

```mermaid
flowchart TD
    A[fetch<br/>npad.FetchCounts] --> B[data/raw_*.csv]
    B --> C[drift<br/>drift.Analyse]
    C --> D[REPORT.md<br/>crosswalks/*.csv]
    E[sample<br/>npad.FetchSample] --> F[convert<br/>npad.Convert]
    F --> G[validate<br/>Application.Validate]
    H[vocab/data/*.json] --> C
    H --> F
    H --> I[schema<br/>model.JSONSchema]
    I --> J[planning-application.schema.json]
```

| Step | Command | Function | What it does |
|---|---|---|---|
| 1 | `meitheal fetch` | `npad.FetchCounts` | Group-by counts of each label per authority, to `data/raw_<Field>.csv` |
| 2 | `meitheal drift` | `drift.Analyse`, `Report.WriteCrosswalk`, `Report.Markdown` | Maps every raw label with `vocab`, reports coverage and distinct values, writes `crosswalks/*.csv` and `REPORT.md` |
| 3 | `meitheal sample` | `npad.FetchSample` | Downloads raw records, `-n` at a time from `-offset` |
| 4 | `meitheal convert` | `npad.Convert` | Raw NPAD attributes to `model.Application`; the raw label is kept in `status_raw`, `application_type_raw`, `decision_raw` |
| 5 | `meitheal validate` | `Application.Validate` | Required fields, ID consistency, vocabulary codes, ISO dates, date order, ITM bounds, non-negative counts |
| 6 | `meitheal schema` | `model.JSONSchema`, `model.OCRKitSchema` | Generates the JSON Schema; enums come from `vocab`, and a test keeps the struct and schema in step |

`Validate` returns `model.Issue` values with severity `error` (the record breaks the schema) or `warning` (suspicious but possible, such as a decision date before the received date).

`OCRKitSchema` is the same schema without `x-personal-data`, because ocrkit's parser rejects unknown extension keywords.

### Vocabulary mapping

A vocabulary file lists canonical `codes` and ordered regular-expression `rules`. `vocab.Normalise` compares `vocab.Key(raw)` (upper-cased, tidied) with each rule in order; **the first match wins**. A label no rule matches comes back unmapped, never guessed. This file is the one place to edit a mapping.

## Pipeline 2: Returns

Reads a table of counts, one row per entity, and produces `returns.Record` values plus issues.

```mermaid
flowchart TD
    I[CSV rows] --> H[find header<br/>readHeader]
    H --> M[map headings<br/>Package.MapHeading]
    M --> R[resolve entity<br/>Package.Resolve]
    R --> N[read numbers<br/>ParseCount]
    N --> F[fill: repair, infer<br/>fill]
    F --> V[evaluate constraints<br/>returns.Validate]
    V --> O[Records + Issues]
```

| Step | Function | What it does |
|---|---|---|
| 1 | `readHeader` | Scans the first 12 rows for one where at least 3 headings map to columns |
| 2 | `Package.MapHeading` | Explicit rule first, then Jaro-Winkler similarity; fuzzy mappings raise a warning |
| 3 | `Package.MeasureOf` | Reads the measure (`received`, `refused`) from the heading; if absent, the first occurrence of a repeating column takes the first measure |
| 4 | `Package.Resolve` | Row label to canonical entity: exact key, unique prefix, then edit distance of at most 2 with no tie |
| 5 | `ParseCount` | Digits, thousands separators, blank tokens, look-alike repair |
| 6 | `fill` | Copies readable cells, flags repairs, infers one unreadable cell per sum constraint |
| 7 | `returns.Validate` | Evaluates each constraint when all its values are present |

Details and rationale: [Package engine](package-engine.md).

## The web app

`meitheal serve` puts a browser interface on Pipeline 2. The server (`web.Handler`) is stateless: the browser sends the table as rows of text, and `POST /api/check` runs `returns.Parse` and returns the annotated result (`returns.Result` with `Headings` and `Rows`). Images and PDFs are first turned into tables by `ocrkit`. See [Web app](web-app.md).

## What re-runs when

Nothing is cached; every command recomputes. This table says which outputs to regenerate after a change.

| Change | Regenerate |
|---|---|
| A rule in `vocab/data/*.json` | `meitheal drift` (REPORT.md, crosswalks), `meitheal schema` (enums), then `go test ./...` |
| A field in `model.Application` | `meitheal schema` and `meitheal schema -ocrkit`; bump `model.Version` |
| A package's `manifest.json`, `headings.json` or `entities.json` | `meitheal package check <dir>`, then re-run `returns`; if it is the built-in planning package, rebuild the binary (files are embedded) |
| New NPAD data | `meitheal fetch` then `meitheal drift` |
| `web/ui/` (the browser interface) | `make ui`, then commit `web/static`; `go build` embeds the committed files |
| `testdata/` records | `go test ./npad` checks the conversion still has 0 errors |

---

← [Back to index](index.md) | [Next: Package engine →](package-engine.md)
