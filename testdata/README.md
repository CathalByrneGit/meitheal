# testdata

- `npad_sample.jsonl`, `canonical_sample.jsonl`: 1,350 real NPAD records (data.gov.ie, CC-BY 4.0) and their canonical form.
- `planning_returns_2025.csv`: Department of Housing, Local Government and Heritage, "Planning Applications 2025"
  (opendata.housing.gov.ie, CC-BY-SA 4.0). 31 authorities plus a national row, 22 columns. Used as the known-answer
  table for the returns parser and for OCR scoring. Two quirks of the source: Mayo is blank except totals,
  and the national row differs from the sum of the authority rows in 6 of 21 columns.
