"""Write the CSV inputs the end-to-end run uses, from testdata/planning_returns_2025.csv.
usage: python3 -I tools/e2e/mkinputs.py OUT_DIR   (run from the repo root)
The two scan inputs (t11p-1.png, t11_degraded.jpg) are the real table rendered to an image and
a blurred, skewed JPEG; copy them into OUT_DIR yourself (see docs/web-app.md)."""
import csv, sys
out = sys.argv[1]
rows = list(csv.reader(open("testdata/planning_returns_2025.csv", encoding="utf-8-sig")))
ix = {n: i for i, n in enumerate(rows[0])}
def save(name, rs):
    with open(f"{out}/{name}", "w", newline="") as f:
        csv.writer(f).writerows(rs)
save("real.csv", rows)
r = [x[:] for x in rows]; r[1][ix["OtherFunctionalCategories_rec"]] = "o"; save("lookalike.csv", r)
r = [x[:] for x in rows]; r[1][ix["Dwellings_rec"]] = "1!"; r[1][ix["CommercialBuildings_rec"]] = "23d"; save("two_unreadable.csv", r)
save("fuzzy.csv", [["Planning Authority", "Dwelings rec", "Commercial buildings", "Agricultural buildings"], ["Carlow County Council", "159", "15", "28"]])
save("no_header.csv", [["a", "b"], ["1", "2"]])
