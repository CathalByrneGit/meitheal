# OCR model selection (first pass, 2026-12-30 run)

Question: which ocrkit model to use for Irish planning documents. Tool: `tools/bench_ocr.py`
(investigation script, Python on purpose). ocrkit commit `dfb1437`, CPU only (16 cores), 150 dpi.

## Documents (public; not committed, fetch from the URLs)

| Doc | Kind | URL |
|---|---|---|
| form3_sdcc | blank application form, digital | sdcc.ie `.../form-no-3-planning-application-form.pdf` |
| sec5_cork_city | Section 5 declaration form, digital | corkcity.ie `.../section-5-declaration-application-form-jan-2024.pdf` |
| sitenotice_dublin, sitenotice_fingal | site notice templates | dublincity.ie `planning_site_notice.pdf`; fingal.ie `site_notice_sample_form_rev_j-eng_iri_1.pdf` |
| order_acp_319282, order_abp_500753 | appeal orders, **page scans** (JPEG 1280x1744, hidden text layer) | pleanala.ie `.../orders/319/d319282.pdf`, `.../orders/500/d500753.pdf` |
| limerick_ec195 | exempted-development decision, 41 pp, digital | limerick.ie `.../2026-12/ec-195-26-kilmamona-ballinggarry.pdf` |

First two pages of each (14 pages). Reference text = the PDF's own text layer.

## Results (mean over 14 pages)

| Model | F1 | Digit-token recall | s/page |
|---|---:|---:|---:|
| ppocr-v3-english | 0.968 | 0.955 | 0.85 |
| ppocr-v3-latin | 0.969 | 0.971 | 0.88 |
| ppocr-v5-english | 0.962 | 0.944 | 1.34 |
| ppocr-v5-latin | 0.966 | 0.955 | 1.34 |
| ppocr-v5-mobile | 0.954 | 0.923 | 1.44 |
| ppocr-v6-small | 0.968 | 0.982 | 1.37 |
| ppocr-v6-medium | 0.966 | 0.982 | 4.04 |
| pleias-printed | 0.966 | 0.961 | 0.72 |

## What this does and does not show

- **No model is distinguishable** on these documents. Differences are about 1 point, with 14
  pages. v6-medium costs 4x the time for no gain; v5-mobile is slightly worse.
- The documents are **clean**. Hard cases are untested: hand-filled forms, photos, screenshots
  and PDFs of system output (what the CSO receives), faxes, low-resolution scans.
- The metric is bag-of-words overlap. It ignores order and **table structure**, which is what
  matters for returns. The reference text of the scanned orders is probably itself OCR output.
- Digit recall rests on few tokens per page.

## Finding that matters more: one big schema does not work for extraction

`ocrkit extract -schema planning-application.ocrkit.schema.json` on the Dublin site notice
gave wrong values: `decision` = "on the", `appeal.ref` = "use to grant permission.",
`planning_authority` = "to which the planning application will be made". ocrkit looks fields
up by label, so a field called `decision` matches ordinary prose. The record schema also holds
derived fields (`application_id`, `*_raw`, `source*`) that never appear on a page.

Therefore: keep `planning-application.schema.json` as the canonical record, but extract with
**one small schema per document type** (application form, site notice, decision notice,
Section 5 declaration), with labels taken from real forms. Then map into the canonical record.

## Provisional choice

`ppocr-v3-latin` as default: tied for best F1, fastest PaddleOCR model here, 10 MB. Whether its
Latin coverage helps with fadas in Irish names/places was **not tested**. `ppocr-v6-small` is
the alternative if digit accuracy matters most (best digit recall, 31 MB, 1.6x slower).
Revisit after testing hard cases and tables.

## Update: the extraction failures were ocrkit bugs (fixed on a local branch)

Root causes, found by reading `doc/extract.go` and `doc/nested.go` at ocrkit `dfb1437`:

1. `findByLabel` matched a label as a bare substring anywhere in a line, with no word boundary
   and no minimum score, so `decision` matched "...a decision **on the** application...".
2. A wrapped sentence whose OCR line begins with the label's words ("planning authority on
   payment of the prescribed fee...") counted as a labelled value.
3. The "only entity of this type" fallback gave the single date in the text
   ("after 1st October, 1964") to **every** date field of a wide schema.

Fix: branch `fix/label-match-prose` in `~/Projects/ocrkit` (not committed, not pushed): label must be
a whole word at the start of a line or before a colon; without a colon the value must be 8
words or fewer; the entity fallback applies only when one field of that type exists at that
level. Five new tests in `doc/label_test.go`; the full suite passes.

Effect with the full record schema (before -> after):

| Document | Before | After |
|---|---|---|
| Dublin site notice (blank) | 4 wrong fields | none (only `details_url` = the council's own website) |
| Cork City s.5 form (blank) | 9 date fields = 1964-10-01 | none (one wrong `applicant.address`) |
| ACP order 319282 (filled) | not run | `planning_authority` = Fingal County Council (right); `decision` = "GRANT permission for the above proposed development in accordance" (right, cut at the line end) |
| SDCC Form 3 (blank) | not run | one wrong `applicant.address` = "(if any):" |

Still open: `labelScore` lets "Date of decision" fill a field called `decision` (extra words cost
only 0.05 each); positional filling of `*.address` takes question text; a lone URL fills any
single `url` field. One schema per document type avoids most of these.

## Tables: the real target (Department/CSO-style returns)

The Maynooth report's problem is tabular returns: PDFs of system output, Excel, screenshots.
The narrative documents above matter less; for those a person reviewing each record is acceptable.

Test (`tools/score_table.py`): the real Department "Planning Applications 2025" table (data.gov.ie)
rendered to an image, 14 rows x 10 numeric columns = 140 cells, scored for exact positional match.
"Degraded" = scaled to 62%, blurred, skewed 0.6 degrees, JPEG quality 45.

| Reader | Clean | Degraded | s/page |
|---|---:|---:|---:|
| ppocr-v3-latin, default layout | no table found | no table found | - |
| ppocr-v3-latin + `-layout pleias` | 96.4% | 98.6% | ~1.7 |
| ppocr-v6-small + `-layout pleias` | 100% | 99.3% | ~1.7 |
| **pleias-document** (whole page, MIT) | **100%** | **100%** | **0.9** |
| myna-document (Apache-2.0) | 87.9% | 88.6% | 1.2 |

Not tested: ocria-nano (restricted model licence; confirm terms before downloading).

Limits: one synthetic table (140 cells), a digital render of a clean grid. It shows the approach
works; it does not show performance on real iPlan/APAS/Odyssey exports, merged headers, multi-page
tables, or photographs of screens. A real exported report (numbers changed) would settle more than
further synthetic tests.

Provisional recommendation for returns: `pleias-document`. For narrative documents the line models
were indistinguishable (see above).

## Validation layer result (`meitheal returns`)

Same table, same images. After header mapping, number repair and the row-sum checks, all six runs
(3 readers x clean/degraded) recovered 126 of 126 values (14 rows x 8 categories + total): 0 wrong, 0 missing.
`pleias-document` needed no repairs. `ppocr-v3-latin` produced 5 look-alike slips ("o" for 0) on the clean image,
all repaired and flagged; on the degraded image one "1.46" was recovered as 146 from the total, flagged.
So raw OCR accuracy matters less than it did, because the arithmetic catches slips; it does not catch an error
that keeps the sum right.
