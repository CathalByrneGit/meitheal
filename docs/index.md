# meitheal: documentation

`meitheal` (Irish for neighbours pooling labour on a shared job) is a single Go binary that helps data providers get a statistical return right before delivery: it maps a table's columns, reads and repairs its numbers, checks declared rules, and flags every change for a person to review. Irish planning is the first worked example.

---

## Contents

| Document | What it covers |
|---|---|
| [Worked example: Irish planning](irish-planning.md) | The problem, what was built, the drift evidence, the planning-returns package, results and limits |
| [Data sources](data-sources.md) | NPAD, the Department returns table, OCR input; schemas, licences and known quirks |
| [Architecture overview](architecture-overview.md) | The two pipelines, step by step, and what re-runs when |
| [Package engine](package-engine.md) | The hard part: heading mapping, number repair, inference from totals, and what is flagged |
| [Web app](web-app.md) | `meitheal serve`: review a return in the browser, with screenshots, security model and limits |
| [Browser version](browser-version.md) | The same app as a web page with nothing to install: what works, what does not, how to build and publish it |
| [Interfaces](interfaces.md) | CLI commands, record and issue formats, package file format, exit codes |
| [Developer guide](developer-guide.md) | Dependencies, build, tests, writing a package, troubleshooting, project tree |
| [OCR model selection](ocr-model-selection.md) | Benchmark results behind the OCR model recommendations |

---

## Where it fits

```mermaid
flowchart LR
    A[NPAD<br/>516k applications] --> P[meitheal<br/>schema, vocab, drift]
    S[Scanned or exported<br/>return tables] --> O[ocrkit<br/>table OCR]
    X[Excel or CSV<br/>return tables] --> E
    O --> E[meitheal returns<br/>map, repair, validate]
    P --> C[Canonical schema +<br/>crosswalks + REPORT.md]
    E --> R[Validated JSONL<br/>plus review flags]
    R --> D[Delivery to the<br/>receiving body, e.g. CSO]
```

## The project in one sentence

It lets a data provider check a return table against a JSON package of rules, with every repair flagged for a person to review; the Irish planning package also comes with a measured vocabulary drift and one canonical application schema.

## Two pipelines (both from the Irish planning example)

| Pipeline | Input | Output | Page |
|---|---|---|---|
| **Applications** | NPAD records | Canonical `Application` JSONL, `REPORT.md`, `crosswalks/*.csv`, JSON Schema | [Architecture overview](architecture-overview.md#pipeline-1-applications) |
| **Returns** | A table of counts per entity (CSV, or OCR output) | `Record` JSONL plus issues on stderr | [Architecture overview](architecture-overview.md#pipeline-2-returns) |

## Quick start

```bash
go build -o meitheal ./cmd/meitheal
./meitheal serve                                # the web app, on http://127.0.0.1:8080
./meitheal package show                       # what the planning package checks
./meitheal returns -in testdata/planning_returns_2025.csv -period 2025 > out.jsonl
# 32 records, 0 errors, 0 warnings
```

## Status

Mappings and rules are drafts that **no planner has reviewed**. Everything has been tested on the published NPAD data and one published returns table, nothing on a real iPlan, APAS or Odyssey export. See [Package engine: limits](package-engine.md#assumptions-and-limitations).

---

[Next: Worked example: Irish planning →](irish-planning.md)
