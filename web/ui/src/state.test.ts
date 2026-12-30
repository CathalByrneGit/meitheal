import { describe, expect, it, vi } from "vitest";
import { applyEdit, canExport, cellIcon, cellTone, debounce, gridModel, issueTarget, nextIndex, pinsAfterConfirm } from "./state";
import type { CheckResponse, RowResult } from "./api";

describe("cellTone", () => {
  it("maps each status to a tone", () => {
    expect(cellTone("ok")).toBe("neutral");
    expect(cellTone("blank")).toBe("neutral");
    expect(cellTone("")).toBe("neutral");
    expect(cellTone("repaired")).toBe("warning");
    expect(cellTone("inferred")).toBe("info");
    expect(cellTone("unreadable")).toBe("danger");
  });
});

describe("cellIcon", () => {
  it("never relies on colour alone: every state that needs review has its own glyph", () => {
    const glyphs = (["repaired", "inferred", "unreadable"] as const).map(cellIcon);
    expect(glyphs.every((g) => g.length > 0)).toBe(true);
    expect(new Set(glyphs).size).toBe(3);
    expect(cellIcon("ok")).toBe("");
  });
});

describe("applyEdit", () => {
  const grid = [["a", "b"], ["c"]];
  it("returns a new grid and leaves the input alone", () => {
    const out = applyEdit(grid, 0, 1, "x");
    expect(out).toEqual([["a", "x"], ["c"]]);
    expect(grid).toEqual([["a", "b"], ["c"]]);
    expect(out[1]).toBe(grid[1]); // untouched rows are shared, not copied
  });
  it("pads a short row up to the edited column", () => {
    expect(applyEdit(grid, 1, 3, "z")).toEqual([["a", "b"], ["c", "", "", "z"]]);
  });
});

describe("pinsAfterConfirm", () => {
  it("adds a pin without losing the others or mutating the input", () => {
    const pins = { "1": "dwellings" };
    const out = pinsAfterConfirm(pins, 4, "deferred");
    expect(out).toEqual({ "1": "dwellings", "4": "deferred" });
    expect(pins).toEqual({ "1": "dwellings" });
  });
});

describe("canExport", () => {
  const res = (errors: number, records: number) => ({ errors, records: new Array(records).fill({}) }) as unknown as CheckResponse;
  it("needs no errors and at least one record", () => {
    expect(canExport(res(0, 3))).toBe(true);
    expect(canExport(res(1, 3))).toBe(false);
    expect(canExport(res(0, 0))).toBe(false);
    expect(canExport(null)).toBe(false);
  });
});

describe("issueTarget", () => {
  const rows = [
    { index: 1, entity_id: "carlow-county-council", cells: [{ raw: "Carlow" }, { raw: "1", key: "received.dwellings" }, { raw: "2", key: "all_valid_received" }] },
    { index: 2, entity_id: "cavan-county-council", cells: [{ raw: "Cavan" }, { raw: "3", key: "received.dwellings" }] },
  ] as unknown as RowResult[];
  it("finds the cell an issue is about", () => {
    expect(issueTarget({ severity: "warning", field: "cavan-county-council/received.dwellings", message: "" }, rows)).toEqual({ row: 1, col: 1 });
    expect(issueTarget({ severity: "error", field: "carlow-county-council/all_valid_received", message: "" }, rows)).toEqual({ row: 0, col: 2 });
  });
  it("returns null when the issue is not about one cell", () => {
    expect(issueTarget({ severity: "warning", field: "header", message: "" }, rows)).toBeNull();
    expect(issueTarget({ severity: "warning", field: "row 7", message: "" }, rows)).toBeNull();
    expect(issueTarget({ severity: "error", field: "nobody/received.dwellings", message: "" }, rows)).toBeNull();
  });
});

describe("debounce", () => {
  it("runs once after the quiet period with the last arguments", () => {
    vi.useFakeTimers();
    const fn = vi.fn();
    const d = debounce(fn, 150);
    d(1); d(2); d(3);
    expect(fn).not.toHaveBeenCalled();
    vi.advanceTimersByTime(150);
    expect(fn).toHaveBeenCalledTimes(1);
    expect(fn).toHaveBeenCalledWith(3);
    vi.useRealTimers();
  });
});

describe("gridModel", () => {
  const rows = [["Authority", "Dwellings"], ["Carlow", "159"], ["Cavan", "x"]];
  it("falls back to the raw table when there is no check result", () => {
    const g = gridModel(rows, null);
    expect(g.headers).toEqual(["Authority", "Dwellings"]);
    expect(g.headerIndex).toBe(0);
    expect(g.rows.map((r) => r.index)).toEqual([1, 2]);
    expect(g.rows[1].cells[1]).toEqual({ raw: "x" });
  });
  it("uses the checked rows and headings when there is a result", () => {
    const result = {
      header: 0,
      headings: [{ index: 0, raw: "Authority", mapped: true }, { index: 1, raw: "Dwellings", mapped: true }],
      rows: [{ index: 1, label: "Carlow", recognised: true, cells: [{ raw: "Carlow" }, { raw: "159", status: "ok" }] }],
    } as unknown as CheckResponse;
    const g = gridModel(rows, result);
    expect(g.headers).toEqual(["Authority", "Dwellings"]);
    expect(g.rows).toHaveLength(1);
    expect(g.rows[0].cells[1].status).toBe("ok");
  });
  it("copes with an empty table", () => {
    expect(gridModel([], null)).toEqual({ headerIndex: 0, headers: [], rows: [] });
  });
});

describe("nextIndex", () => {
  it("steps forward through the issues and wraps to the first", () => {
    expect(nextIndex(-1, 3)).toBe(0);
    expect(nextIndex(0, 3)).toBe(1);
    expect(nextIndex(2, 3)).toBe(0);
  });
  it("has no next issue when there are none", () => {
    expect(nextIndex(-1, 0)).toBe(-1);
    expect(nextIndex(4, 0)).toBe(-1);
  });
  it("starts again from the first when the list shrank under the cursor", () => {
    expect(nextIndex(7, 3)).toBe(0);
  });
});
