# Worked example: Irish planning

← [Back to index](index.md)

Irish planning is the first thing `meitheal` was built for, and the case that shaped the design. This page covers the problem, what was built for it, what it found, and what is still unproven.

---

## The problem

Kayanan, Davret, Mutter and Kitchin (Maynooth, 2024), *The digitalisation of the Irish planning system: development, fragmentations and frictions*, describe a system that is digital but fragmented:

| Finding in the report | Consequence for data |
|---|---|
| Seven planning systems across the 31 authorities (24 on iPlan, 5 on APAS, 2 on Odyssey) | Every system records the same facts in its own words |
| Vocabularies drift over time and between authorities | The same decision is spelled many ways |
| Some application types are handled outside the main systems | Gaps in the national picture |
| National returns to the CSO are recoded by hand from Excel, PDFs, screenshots and paper | Slow, error-prone, hard to audit |
| The national database is built by an ETL that is itself fragile | Quirks such as truncated labels |

The report is a slide deck, not a software specification. It describes the friction; it does not define a schema or a tool.

## Two things built

```mermaid
flowchart LR
    subgraph A[Applications: the national database]
        N[NPAD records] --> V[vocab: map labels to codes]
        V --> S[Canonical Application<br/>+ JSON Schema]
        V --> R[Drift REPORT.md<br/>+ crosswalks]
    end
    subgraph B[Returns: the periodic tables]
        T[Return table<br/>Excel, PDF, scan] --> E[meitheal returns<br/>planning-returns package]
        E --> O[Checked records<br/>+ review flags]
    end
```

| | Applications | Returns |
|---|---|---|
| Question | Can we publish one record shape the 31 authorities' data fits? | Can a provider check a table before it is delivered? |
| Input | NPAD, 516,498 records | A table of counts per authority |
| Output | `model.Application`, JSON Schema, drift report, crosswalks | `returns.Record` JSONL with issues |
| Where | `vocab/`, `model/`, `npad/`, `drift/` | `packages/planning-returns/`, `pack/`, `returns/` |
| Tested on | 1,350 real records | The real 2025 Department table, and OCR renderings of it |

## Applications: the canonical record and the drift

NPAD labels (status, type, decision) are free text. `meitheal fetch` counts them per authority and `meitheal drift` maps each through the rules in `vocab/data/`:

| Field | Raw distinct values | After trimming and case | Canonical codes |
|---|---:|---:|---:|
| `ApplicationStatus` | 145 | 115 | 10 |
| `ApplicationType` | 75 | 59 | 13 |
| `Decision` | 190 | 157 | 11 |

Every record is mapped except a handful. 12, 10 and 33 distinct values stay unmapped in the three fields, and none is guessed. Cork County Council alone uses 44 distinct raw labels that reduce to 10 canonical statuses. The full tables are in `REPORT.md`, and the per-label mappings in `crosswalks/*.csv`.

Examples of what drift looks like, from the `Decision` field: `Grant Permission` and `GRANT PERMISSION & REFUSE PERMISSION` are different outcomes; `CONDITIONAL` is ambiguous; `APPLICATION DECLARED INVA` is a label truncated at 25 characters by the national ETL. Try your own:

```bash
meitheal normalise Decision "Grant Permission" "GRANT PERMISSION & REFUSE PERMISSION"
```

The canonical `Application` record keeps the raw label next to the code (`decision_raw`), so nothing is lost. Its JSON Schema is generated from the Go type, with enums taken from the vocabularies. Converting the 1,350-record sample gives 0 errors and one real data anomaly (Dublin City 3095/21, an appeal decision dated before the submission).

## Returns: the planning-returns package

The Department's "Planning Applications 2025" table has one row per authority: eight development categories received, eight refused, and totals. The package `packages/planning-returns/` encodes it:

- **Entities:** the 31 authorities and the national `Ireland` row, with aliases for spellings that differ from NPAD.
- **Columns:** 21 (`all_valid_received`, `invalid`, `all_refused`, `decided_8_weeks`, `deferred`, and the eight categories under `received.` and `refused.`).
- **Constraints, all drawn from what the real table satisfies:**

| Constraint | Severity | Holds in the real table |
|---|---|---|
| Counts are not negative | error | yes |
| The eight received categories sum to `all_valid_received` | error | all 32 rows |
| The eight refused categories sum to `all_refused` | error | all 32 rows |
| `all_refused` is at most `all_valid_received` | warning | yes, but refusals can relate to earlier receipts |

- **Checks deliberately not made** (`notChecked`):
  - The national row equals the sum of authorities. In the published table it differs in 6 of 21 columns, so the check would flag the source's own discrepancies.
  - `decided_8_weeks` is at most `all_valid_received`. Donegal and Galway City exceed it.

### OCR end to end

The real table was rendered to an image (clean, and a blurred, skewed JPEG) and read by three models through `ocrkit`:

| Model | Result |
|---|---|
| `pleias-document` | 140 of 140 values correct, clean and degraded |
| `ppocr-v6-small` with `-layout pleias` | 140 of 140 |
| `ppocr-v3-latin` with `-layout pleias` | 140 of 140 after repair; made 5 `o`→`0` slips on the clean image and 2 on the degraded one, all repaired and flagged |

Cell-level accuracy before repair, and the narrative-document benchmark, are in [OCR model selection](ocr-model-selection.md). How repair and inference work: [Package engine](package-engine.md).

## What this does not show

- **Synthetic input.** The tables are real data rendered to images, not submissions from iPlan, APAS or Odyssey. No such export has been tested.
- **Unreviewed rules.** Vocabulary mappings and package constraints are first drafts. Ambiguous ones (Decision `CONDITIONAL` to `GRANTED_CONDITIONAL`; Status `APPLICATION FINALISED` to `FINALISED`) need a planner's sign-off.
- **NPAD only.** The application schema is tested on NPAD, not on authority systems' own exports or on real application forms.
- **Raw application forms.** Extracting fields from application documents was tried on 12 public documents: reliable for An Bord Pleanála orders, poor elsewhere. That work is parked until documents and per-document schemas with labels from real forms are available.
- **Units.** NPAD does not document the units of `site_area` and `floor_area`.
- **Personal data.** Applicant fields are marked `x-personal-data` in the schema.

## Relation to UK Open Digital Planning

[ODP](https://opendigitalplanning.org/) publishes [digital-planning-data-schemas](https://github.com/theopensystemslab/digital-planning-data-schemas) (MPL-2.0, JSON Schema). Its README says the schemas are work in progress at v0, that the `Application` schema is temporary, and that MHCLG's [planning-application-data-specification](https://github.com/digital-land/planning-application-data-specification) is meant to replace it around autumn 2026. `meitheal` does not reuse ODP's schema; it follows the same approach (versioned JSON Schema) for Irish data. Whether to align field names with MHCLG's specification is open.

## What this example taught the design

| Lesson | Where it shows |
|---|---|
| Real data breaks plausible rules, so rules come from the data and the rest are recorded | `notChecked` in the manifest |
| A repaired number must be visible | Repairs and inferences are warnings |
| A missing number is not zero | `Record.Values` omits unread cells |
| Wrong mappings cost more than unmapped ones | Fuzzy matching refuses below its threshold |
| The engine should not know about planning | A different package (sales, feed purchases) runs in the tests with no planning code |

---

← [Back to index](index.md) | [Next: Data sources →](data-sources.md)
