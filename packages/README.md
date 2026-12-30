# Packages

A package tells the table engine what one kind of return looks like. Planning applications is
the first (`planning-returns/`). To support another return, write a new directory of three JSON files;
no Go is needed. Check it with `meitheal package check <dir>`, use it with
`meitheal returns -pkg <dir>`.

## Files

**`manifest.json`**

| Key | Meaning |
|---|---|
| `name`, `version`, `description`, `kind` | `kind` must be `table-return`. |
| `entities`, `headings` | File names of the two files below. |
| `entityColumn` | The heading code that holds the row's name (e.g. `authority`). |
| `measures` | Optional dimensions that repeat a set of columns, each with a `pattern` matched against the heading, e.g. received/refused. |
| `repeating` | Heading codes that repeat once per measure. Key becomes `measure.code`. A heading that does not say its measure takes it from order of appearance: first occurrence, first measure. |
| `constraints` | Declarative checks, below. |
| `notChecked` | Checks considered and left out, each with the reason. Shown by `package show`. |

**`headings.json`**: a vocabulary (same format as `vocab/data/*.json`): the column codes, each with a description and
optional `aliases`, and optional ordered regular-expression `rules` mapping heading text (upper-cased, punctuation
tidied) to a code. Rules are for precision; you can write none and rely on aliases (see Fuzzy headings).

**`entities.json`**: the known rows and accepted spellings, plus an optional total row:
`{"entities":[{"name":"...","aliases":["..."]}],"total":{"name":"Ireland","aliases":[]}}`.
Rows are matched ignoring case, punctuation and fadas, by unique prefix, and within two OCR errors.

## Fuzzy headings

A heading no rule matches is compared by Jaro-Winkler similarity with each column's code, description and aliases
(measure words such as "rec" are ignored). It maps only if the best similarity is at least `threshold` (default
0.92) and leads the next-best column by `margin` (default 0.02); otherwise it stays unmapped. **Every fuzzy mapping is
reported as a warning so a person confirms it.** Tune or switch off in the manifest:
`"fuzzy": {"threshold": 0.95, "margin": 0.03}` or `"fuzzy": {"disabled": true}`.

Measured on the 23 real planning headings with no rules and no aliases at all: 19 mapped correctly, 0 wrongly,
4 left unmapped (run-together words like `GovHealthandEducation`; "All refused"). Add an alias, or a rule, for those.
It is a naive step, chosen to fail by not mapping rather than by mapping wrongly.

## Constraints

Operands are canonical keys, or `prefix.*` for every key under a prefix (`received.*`).
Each has an `id`, a `severity` (`error` or `warning`) and a `description`.

| `type` | Fields | Checks |
|---|---|---|
| `nonNegative` | | every value is >= 0 |
| `sumEquals` | `parts[]`, `total` | the parts add up to the total |
| `lessOrEqual` | `a`, `b` | a <= b |

A constraint only runs when every value it needs is present: a missing value is not a zero.
`sumEquals` also drives repair: if exactly one part is unreadable it is inferred from the total, and if
the total is unreadable it is inferred from the parts. Either way the cell is flagged for review.

## Choosing severities

Make a rule an `error` only if the real published data satisfies it. Where a rule is plausible but the
data breaks it, leave it out and record why under `notChecked` (the planning package does this for
the national total row and for decisions within eight weeks). Test a new package against a real,
known-good table before trusting it.

## Limits

One table shape only: a header row, one row per entity, numeric cells. Multi-level headers, tables
split across pages, non-numeric measures and cross-table rules are not supported.
