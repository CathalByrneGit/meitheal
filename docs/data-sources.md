# Data sources

← [Back to index](index.md)

Everything `meitheal` reads: two public datasets, optional OCR output, and the package files that configure the engine.

---

## NPAD: National Planning Application Database

| Item | Value |
|---|---|
| What | National register of planning applications from all 31 authorities |
| Access | ArcGIS FeatureServer, `npad.Endpoint` (`https://services.arcgis.com/NzlPQPKn5QF9v2US/arcgis/rest/services/IrishPlanningApplications/FeatureServer/0/query`) |
| Licence | CC-BY 4.0 (data.gov.ie) |
| Size | About 516,498 records, 37 fields |
| Freshness | Manual: run `meitheal fetch` again. Nothing polls. |
| Used by | `npad.FetchCounts` (label counts), `npad.FetchSample` (records), `npad.Convert` (to canonical) |

`FetchCounts` asks the server for group-by statistics (authority and field value), so the table is never bulk-downloaded. `FetchSample` pages with `resultOffset` ordered by `OBJECTID`.

### Vocabulary drift in NPAD

The status, type and decision labels are free text, so each authority spells them differently. `meitheal fetch` writes `data/raw_<Field>.csv` for five fields; vocabularies exist for three of them.

| NPAD field | Counts fetched | Vocabulary in `vocab/data/` |
|---|---|---|
| `ApplicationStatus` | yes | `ApplicationStatus.json` |
| `ApplicationType` | yes | `ApplicationType.json` |
| `Decision` | yes | `Decision.json` |
| `AppealStatus` | yes | none yet |
| `AppealDecision` | yes | none yet |

`REPORT.md` holds the current distinct-value counts per field and per authority. It is generated, so quote it rather than copying numbers into other docs.

Known quirks:

- Some source values are truncated at 25 characters by the national ETL (for example `APPLICATION DECLARED INVA`). The `Decision` vocabulary has a rule for it.
- `site_area` and `floor_area` units are not documented by NPAD.
- NPAD is itself an ETL product (called PETaL in the Maynooth report) and may hide differences between source systems.
- `Dublin City 3095/21` has an appeal decision dated before its submission. It is a real anomaly that `Application.Validate` reports as a warning.

## Department returns table

| Item | Value |
|---|---|
| What | "Planning Applications 2025": one row per authority, plus a national row |
| Source | opendata.housing.gov.ie, licence CC-BY-SA 4.0 |
| In this repo | `testdata/planning_returns_2025.csv` |
| Shape | 31 authorities + `Ireland`, 22 columns |

Columns: `PlanningAuthority`, the eight `_rec` categories (`Dwellings_rec`, `CommercialBuildings_rec`, `BuildingsforAgriculture_rec`, `IndustrialBuildings_rec`, `GovHealthandEducation_rec`, `OtherBuildingsforSocialUse_rec`, `CivilEngineering_rec`, `OtherFunctionalCategories_rec`), `all_valid_received`, `Invalid`, the eight `_ref` categories, `all_refused`, `decided_8_weeks`, `deferred`.

What the real data does, which sets the rules in `packages/planning-returns/manifest.json`:

| Fact | Consequence |
|---|---|
| In all 32 rows the eight `_rec` columns sum to `all_valid_received`, and the eight `_ref` columns to `all_refused` | These are `error` constraints |
| The national row differs from the sum of authority rows in 6 of 21 columns | Not checked, listed under `notChecked` |
| `decided_8_weeks` exceeds `all_valid_received` for Donegal and Galway City | Not checked, listed under `notChecked` |
| Mayo is blank except for totals; Tipperary's `CivilEngineering_rec` is blank | Blank is "not read", never zero |

## OCR input

Scanned or photographed tables are read by [ocrkit](https://github.com/CathalByrneGit/ocrkit) (MIT), which `meitheal` does not import. The hand-off is CSV on stdin:

```bash
ocrkit csv -what tables -model pleias-document scan.png | ./meitheal returns -period 2025
```

| Model | Layout flag | Cell accuracy, clean / degraded image |
|---|---|---|
| `pleias-document` | none | 100% / 100% |
| `ppocr-v6-small` | `-layout pleias` | 100% / 99.3% |
| `ppocr-v3-latin` | `-layout pleias` | 96.4% / 98.6% |
| `myna-document` | none | 87.9% / 88.6% |

Measured on 140 cells of the real table rendered to an image and to a blurred, skewed JPEG. The default PaddleOCR layout found no table at all. See [OCR model selection](ocr-model-selection.md) for the narrative-document benchmark.

## Package files

A package is a directory with `manifest.json`, `headings.json` and `entities.json`. The built-in `packages/planning-returns` is embedded in the binary by `packages.Planning()`. See [Interfaces](interfaces.md#package-file-format).

## How the sources feed the pipelines

```mermaid
flowchart LR
    N[NPAD FeatureServer] -->|FetchCounts| RC[data/raw_*.csv]
    N -->|FetchSample| RS[raw NPAD JSONL]
    RC -->|drift.Analyse| RP[REPORT.md + crosswalks/]
    RS -->|npad.Convert + vocab| CA[canonical JSONL]
    D[Department table CSV] --> RT[returns.Parse]
    O[ocrkit table CSV] --> RT
    PK[package dir or embedded package] --> RT
    RT --> RR[Record JSONL + issues]
```

---

← [Back to index](index.md) | [Next: Architecture overview →](architecture-overview.md)
