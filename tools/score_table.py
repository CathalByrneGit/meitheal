"""Cell-level accuracy of ocrkit table extraction against known values.
usage: OCRKIT=/path/to/ocrkit score_table.py <image> <model> [layout]
Ground truth: gt11.json, 14 rows x 10 numeric columns of the real Department planning-returns table
(data.gov.ie 'Planning Applications 2025'), rendered to PDF/PNG by Chrome and, for the degraded
image, scaled to 62%, blurred, skewed 0.6 degrees and saved as JPEG quality 45. Only rows whose
authority name is recognised in the OCR output are scored; the rest count as missed.
"""
import csv, io, json, os, re, subprocess, sys

img, model = sys.argv[1], sys.argv[2]
layout = sys.argv[3] if len(sys.argv) > 3 else ""
here = os.path.dirname(os.path.abspath(__file__))
gt = json.load(open(f"{here}/gt11.json"))["rows"]
# OCRKIT: path to the ocrkit binary (default: on PATH)
cmd = [os.environ.get("OCRKIT", "ocrkit"), "csv", "-what", "tables", "-model", model, img]
if layout:
    cmd += ["-layout", layout]
out = subprocess.run(cmd, capture_output=True, text=True, timeout=300).stdout
rows = list(csv.reader(io.StringIO(out)))
key = lambda s: re.sub(r"[^a-z]", "", s.lower())

# Which ground-truth rows are on this image? Those whose authority appears in the OCR text.
text = key(" ".join(" ".join(r) for r in rows))
on_page = [g for g in gt if key(g[0]) in text]
found = cells = ok = ok_any = colmis = 0
for g in on_page:
    cand = [r for r in rows if r and key(r[0]).startswith(key(g[0])[:8])]
    if not cand:
        continue
    r = cand[0]
    found += 1
    if len(r) != len(g):
        colmis += 1
    for i in range(1, len(g)):
        cells += 1
        if i < len(r) and r[i].strip() == g[i]:
            ok += 1
        if g[i] in [c.strip() for c in r[1:]]:
            ok_any += 1
print(f"{os.path.basename(img):18s} {model:16s} {layout or 'default':7s} rows on image={len(on_page):2d} found={found:2d} "
      f"cell exact (positional)={ok}/{cells}={ok/max(1,cells):.3f} value present in row={ok_any/max(1,cells):.3f} "
      f"rows with wrong column count={colmis}")
