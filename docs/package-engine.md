# Package engine

← [Back to index](index.md)

How `returns.Parse` turns a table of numbers, however it arrived, into checked records. It fixes only what it can fix safely, and flags every fix for a person.

---

## The problem

A data provider hands over a table that came from Excel, a PDF or a scan. Three things go wrong:

| What goes wrong | Example | Without this engine |
|---|---|---|
| Headings differ from the receiver's | `Dwellings rec`, `Dwelings`, `DWELLINGS_REC` | Columns land in the wrong place |
| Numbers are misread | `46o` for `460`, `1.46` for `146` | A wrong figure is delivered unnoticed |
| Numbers do not add up | Categories sum to 250, total says 251 | The receiver finds it, weeks later |

## The method

1. **Find the header.** `readHeader` tries each of the first 12 rows and takes the first where at least 3 headings map to columns.
2. **Map each heading.** `Package.MapHeading` applies the explicit rules in `headings.json` in order. If none matches, similarity is tried (below).
3. **Pick the measure.** Repeating columns such as `dwellings` exist once per measure (`received.dwellings`, `refused.dwellings`). The measure comes from the heading text (`REC`, `REFUS`), or else from order: first occurrence, first measure.
4. **Resolve each row's entity.** `Package.Resolve` tries an exact key, then a unique prefix, then edit distance of at most 2 with no tie. Keys under 4 letters are rejected. A name containing digits keeps them, so `Q1 2026` and `Q2 2026` stay different.
5. **Read each cell.** `ParseCount` accepts plain digits and thousands separators. Blank tokens (`""`, `-`, `–`, `—`, `n/a`, `na`, `nil`) are blank, not zero. Anything else is unreadable.
6. **Repair, then infer** (below).
7. **Evaluate constraints** with `returns.Validate`, only for those whose values are all present.

### Look-alike repair

In a token made **entirely** of digits and the letters `o O l I |`, the letters are read as `0` and `1`. Each such repair raises a warning. `46o` becomes 460 (warning); `4o6x` is unreadable, because of the `x`.

### Inference from a total

A `sumEquals` constraint gives the engine a second way to know a number:

| Situation | Action |
|---|---|
| Exactly one unreadable part, total known | Part = total − the other parts; flagged |
| Total unreadable, all parts known | Total = sum of the parts; flagged |
| Two or more unreadable in one group | Nothing guessed; one error per unreadable cell |

Measured on the real table read by three OCR models, clean and degraded: 126 of 126 values correct after repair and inference. `ppocr-v3-latin` made five `o`→`0` slips, all repaired and flagged. One misread `1.46` was inferred as 146 from its total.

### Fuzzy heading matching

When no rule matches a heading, the engine compares it with each column's `code`, `description` and `aliases` by Jaro-Winkler similarity. Measure words (`rec`, `refused`) are removed first.

| Parameter (`fuzzy` in the manifest) | Default | Effect |
|---|---|---|
| `threshold` | 0.92 | Minimum similarity to accept |
| `margin` | 0.02 | Minimum lead over the next-best column |
| `disabled` | false | Turn fuzzy matching off |

A heading with fewer than 3 letters is never fuzzy-matched. Every fuzzy mapping produces a warning such as `heading "Dwelings rec" mapped to "dwellings" by similarity (0.97); please confirm`.

Measured with no rules and no aliases on the 23 real planning headings: 19 right, 0 wrong, 4 unmapped (run-together words such as `GovHealthandEducation`, and `All refused`). `TestFuzzyAloneNeverMapsWrongOnRealHeadings` holds that line. The test set is small and from one return, so `0.92` is a first value, not a tuned one.

## Manual intervention

The engine never delivers a silent change. The review loop:

1. Run `meitheal returns -in table.csv -period 2025 > out.jsonl`.
2. Read stderr. Every line is an issue; the final line gives counts (`32 records, 0 errors, 0 warnings`).
3. For each `warning`: open the source and confirm the repair, inference or fuzzy mapping, or correct the source.
4. For each `error`: fix the source table. The command exits 1 while errors remain.
5. Re-run until clean.

## Parameters

| Where | Parameter | Effect |
|---|---|---|
| CLI | `-pkg dir` | Use a package directory instead of the built-in planning package |
| CLI | `-period` | Copied to every record |
| `manifest.json` | `fuzzy.threshold`, `fuzzy.margin`, `fuzzy.disabled` | See above |
| `manifest.json` | Constraint `severity` | `error` blocks (exit 1), `warning` advises |
| `headings.json` | `rules`, `aliases` | Precision first, fuzzy second |
| `entities.json` | `aliases` | Extra accepted spellings of an entity |

## Assumptions and limitations

- **Draft rules.** The planning constraints are those the published 2025 table satisfies. They have not been reviewed by a planner.
- **One table shape.** A header row, one row per entity, numeric cells. Multi-level headers, tables split across pages, non-numeric measures and rules across several tables are not supported.
- **Synthetic scans.** OCR results come from the real table rendered to an image, not from a scanned submission from a real system.
- **Look-alike repair is narrow.** Only `o O l I |`. A `5` read as `S`, or `8` as `B`, is unreadable and goes to review.
- **A missing number is not zero.** `Record.Values` omits unreadable cells. A constraint that needs it does not run.
- **Constraints are declarative only.** Judgement calls belong in `notChecked` with a reason, or in a person's review.

---

← [Back to index](index.md) | [Next: Interfaces →](interfaces.md)
