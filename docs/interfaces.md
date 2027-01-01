# Interfaces

← [Back to index](index.md)

What goes in and comes out of `meitheal`: commands, record shapes, exit codes and the package file format. The receiving body or the next tool in the chain depends on these shapes.

---

## Commands

| Command | Reads | Writes | Exit 1 when |
|---|---|---|---|
| `schema [-ocrkit]` | | JSON Schema on stdout | |
| `vocab [field]` | | Vocabularies, or one with its rules | unknown field |
| `normalise <field> <value>...` | | One line per value: `value`, code, `(rule id)`; or `UNMAPPED` | |
| `fetch [-dir data]` | NPAD | `data/raw_<Field>.csv` | network error |
| `drift [-dir data] [-out .]` | `data/raw_*.csv` | `REPORT.md`, `crosswalks/*.csv` | |
| `sample [-n 100] [-offset 0]` | NPAD | Raw NPAD JSONL on stdout | network error |
| `convert [-in file]` | Raw JSONL (stdin) | Canonical JSONL | |
| `validate [-in file]` | Canonical JSONL (stdin) | Issues | any `error` |
| `returns [-pkg dir] [-in t.xlsx] [-sheet name] [-period 2025]` | Excel (`.xlsx`) or CSV table (stdin by default), told apart by content. `-sheet` takes a name, or a number counted over the visible sheets that are not empty; it is required when more than one sheet has a table | `Record` JSONL on stdout, issues on stderr | any `error` |
| `serve [-addr 127.0.0.1:8080] [-pkg dir]... [-ocrkit path]` | Packages, and uploads in the browser | A local web page and JSON API | the address is not loopback, or a package is invalid |
| `package check <dir>` | A package directory | `ok: name version: N columns, N entities, N constraints` | invalid package |
| `package show [dir]` | Default: built-in package | Columns, constraints, `notChecked` | invalid package |
| `package schema [dir]` | Default: built-in package | JSON Schema of its records | invalid package |

## HTTP API

Served by `meitheal serve` on loopback. All bodies are JSON except uploads and exports. Errors are `{"error": "message"}`.

| Route | Request | Response |
|---|---|---|
| `GET /api/info` | | `{version, ocrkit, packages:[{id,name,version,description}]}`; `ocrkit` is the binary's path, or empty |
| `GET /api/packages/{id}` | | `{id,name,version,description,columns,codes:[{code,description}],constraints,notChecked,entities}` |
| `POST /api/read` | multipart field `file` | `{kind:"csv"\|"xlsx"\|"ocr", tables:[{name, rows}], note}`; `name` is the worksheet, for Excel only |
| `POST /api/check` | `{package, rows, period, pin}` | `{header, headings, rows, records, issues, errors, warnings}` |
| `POST /api/export` | as check, plus `format` (`jsonl` or `csv`) | the file with `Content-Disposition`; **409** while errors remain |

`pin` maps a header column index (as a string) to a column code: `{"1": "dwellings"}`. Status codes: 400 bad request, 403 wrong Host or Origin, 404 unknown package, 413 too large, 415 unsupported file type, 422 no header row, a bad pin, an empty file, an Excel file that cannot be read, or no table in a scan, 501 no ocrkit, 502 ocrkit failed, 504 ocrkit timed out.

Each entry of `rows` in a check response has `index` (the row in the input), `label`, `entity`, `recognised`, and one `cells` entry per column: `{raw, key, status, value, note}`, with `status` one of `ok`, `blank`, `repaired`, `inferred`, `unreadable`. Each heading has `{index, raw, code, key, mapped, fuzzy, pinned, score}`.

## Canonical application record

Produced by `convert`, checked by `validate`. Go type: `model.Application`, schema version `model.Version` (`0.1.0`). Bump the version on any change to fields or vocabularies.

| Field | Type | Notes |
|---|---|---|
| `application_id` | string | `MakeID`: authority slug, `/`, upper-case number without spaces. Example `carlow-county-council/18179` |
| `planning_authority`, `application_number` | string | Required |
| `development_description`, `development_address`, `development_postcode` | string | |
| `itm_easting`, `itm_northing` | number | ITM (EPSG:2157); outside the island's bounding box is a warning |
| `status`, `application_type`, `decision` | string | Canonical codes from `vocab/data/` |
| `status_raw`, `application_type_raw`, `decision_raw` | string | The label as published, kept for audit |
| `land_use_code`, `one_off_house` | string | |
| `site_area`, `floor_area` | number | Units undocumented by NPAD |
| `num_residential_units` | integer | Negative is an error |
| `received_date`, `withdrawn_date`, `decision_date`, `decision_due_date`, `grant_date`, `expiry_date`, `fi_request_date`, `fi_received_date` | string | ISO `YYYY-MM-DD`; out-of-order dates are warnings |
| `appeal` | object | `ref`, `status`, `decision`, `submitted_date`, `decision_date` |
| `applicant` | object | `forename`, `surname`, `address`. **Personal data**, marked `x-personal-data` in the schema |
| `details_url`, `source`, `source_etl_date` | string | Provenance |

Example (shortened): `{"application_id":"carlow-county-council/18179","planning_authority":"Carlow County Council","status":"FINALISED","status_raw":"APPLICATION FINALISED", ...}`

Canonical codes: see `meitheal vocab ApplicationStatus` (and `ApplicationType`, `Decision`). `Decision` codes include `GRANTED`, `GRANTED_CONDITIONAL`, `GRANTED_UNCONDITIONAL`, `REFUSED`, `SPLIT`, `INVALID`, `WITHDRAWN`, `FI_REQUESTED`, `EXEMPT`, `NOT_EXEMPT`, `NONE`.

## Return record

Produced by `returns`, one JSON object per line. Go type: `returns.Record`.

| Field | Type | Meaning |
|---|---|---|
| `package` | string | Package name, for example `planning-returns` |
| `entity` | string | Canonical entity name |
| `entity_id` | string | Slug of the entity |
| `period` | string | From `-period`; omitted if empty |
| `total` | boolean | `true` for the total row (the national row); omitted otherwise |
| `values` | object | Canonical key to integer. **Only numbers that were read.** A missing key means no readable number, not zero |
| `source` | string | Input file name |

Keys are the column code, or `measure.code` for repeating columns: `all_valid_received`, `invalid`, `all_refused`, `decided_8_weeks`, `deferred`, `received.dwellings`, `refused.dwellings`, and so on for the eight categories. `meitheal package schema` lists them all.

```json
{"package":"planning-returns","entity":"Carlow County Council","entity_id":"carlow-county-council","period":"2025","values":{"all_refused":17,"all_valid_received":251,"received.dwellings":159,"refused.dwellings":12},"source":"testdata/planning_returns_2025.csv"}
```

Included: every row whose label resolves to a known entity or the total row. A row that does not resolve gives a warning and is dropped.

## Issue format

Printed one per line on stderr by `returns` and `validate`. Go type: `model.Issue` (`severity`, `field`, `message`).

| Severity | Meaning | Effect |
|---|---|---|
| `error` | The data breaks a rule or a number could not be recovered | Exit 1 |
| `warning` | A repair, inference or fuzzy mapping happened, or a soft rule failed | Review it; exit 0 |

Field `header` marks a fuzzy heading mapping.

## Package file format

A package is three JSON files in one directory.

**`manifest.json`**

| Key | Meaning |
|---|---|
| `name`, `version`, `description`, `kind` | `kind` must be `table-return` |
| `entities`, `headings` | File names |
| `entityColumn` | Heading code holding the row's name, for example `authority` |
| `measures` | Optional list of `{id, pattern}` dimensions that repeat a set of columns |
| `repeating` | Heading codes that repeat once per measure |
| `constraints` | Declarative checks, below |
| `notChecked` | Checks considered and left out, each with `id` and `reason` |
| `fuzzy` | Optional `{threshold, margin, disabled}` |

**Constraint types.** Operands are canonical keys, or `prefix.*` for every key under a prefix. Each has `id`, `severity` (`error` or `warning`) and `description`.

| `type` | Fields | Checks |
|---|---|---|
| `nonNegative` | | Every value is at least 0 |
| `sumEquals` | `parts[]`, `total` | The parts add up to the total; also drives repair |
| `lessOrEqual` | `a`, `b` | a is at most b |

**`headings.json`**: a vocabulary: `codes` (each with `code`, `description`, optional `aliases`) and optional ordered `rules` (`id`, `pattern`, `code`).

**`entities.json`**: `{"entities":[{"name":"...","aliases":["..."]}],"total":{"name":"Ireland","aliases":[]}}`.

`pack.Load` validates all three and refuses a bad package with a reason: unknown column, unknown constraint type, bad severity, duplicate ID, or two totals.

A guide to writing one is in [packages/README.md](../packages/README.md).

---

← [Back to index](index.md) | [Next: Developer guide →](developer-guide.md)
