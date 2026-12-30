"""Score OCR models on planning-document pages against the PDF's own text layer.

Metric: bag-of-words F1 over alphanumeric tokens (case-folded), plus recall on
tokens containing a digit (reference numbers, dates, areas), the ones that matter
for planning data. Reference text is the PDF text layer, which for the scanned
Pleanala orders is itself probably OCR output: treat scores as relative.
usage: BENCH_DIR=/work/dir [OCRKIT=/path/to/ocrkit] bench_ocr.py model [model ...]
BENCH_DIR must hold pages/NAME.png (page images) and pages/NAME.txt (reference text); results go to BENCH_DIR/bench/.
"""
import collections, glob, json, os, re, subprocess, sys, time

S = os.environ.get("BENCH_DIR") or sys.exit("set BENCH_DIR (see the docstring)")
OCRKIT = os.path.expanduser(os.environ.get("OCRKIT", "ocrkit"))
tok = re.compile(r"[A-Za-z0-9ÁÉÍÓÚáéíóú]+")


def bag(t):
    return collections.Counter(w.lower() for w in tok.findall(t))


def score(ref, hyp):
    r, h = bag(ref), bag(hyp)
    ov = sum((r & h).values())
    p = ov / max(1, sum(h.values()))
    rc = ov / max(1, sum(r.values()))
    f1 = 2 * p * rc / max(1e-9, p + rc)
    rd = {k: v for k, v in r.items() if any(c.isdigit() for c in k)}
    hd = {k: v for k, v in h.items() if any(c.isdigit() for c in k)}
    dov = sum((collections.Counter(rd) & collections.Counter(hd)).values())
    drec = dov / max(1, sum(rd.values())) if rd else None
    return f1, drec


pages = sorted(glob.glob(f"{S}/pages/*.png"))
out = {}
for model in sys.argv[1:]:
    rows = []
    for png in pages:
        base = re.sub(r"-0?(\d)\.png$", r"-\1", os.path.basename(png))
        ref = open(f"{S}/pages/{base}.txt", errors="replace").read()
        if len(ref.split()) < 20:
            continue
        t0 = time.time()
        try:
            r = subprocess.run([OCRKIT, "text", "-model", model, png], capture_output=True, text=True, timeout=180)
            hyp, err = r.stdout, r.returncode
        except subprocess.TimeoutExpired:
            hyp, err = "", "timeout"
        dt = time.time() - t0
        f1, drec = score(ref, hyp)
        rows.append({"page": base, "sec": round(dt, 2), "f1": round(f1, 3), "digit_recall": None if drec is None else round(drec, 3), "err": err})
    out[model] = rows
    f1s = [x["f1"] for x in rows]
    dr = [x["digit_recall"] for x in rows if x["digit_recall"] is not None]
    print(f"{model:18s} pages={len(rows):2d} meanF1={sum(f1s)/len(f1s):.3f} minF1={min(f1s):.3f} "
          f"digitRecall={sum(dr)/max(1,len(dr)):.3f} sec/page={sum(x['sec'] for x in rows)/len(rows):.2f}", flush=True)
os.makedirs(f"{S}/bench", exist_ok=True)
json.dump(out, open(f"{S}/bench/results_{'_'.join(sys.argv[1:])[:60]}.json", "w"), indent=1)
