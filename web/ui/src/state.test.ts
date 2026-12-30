import { describe, expect, it, vi } from "vitest";
import { applyEdit, canExport, cellIcon, cellTone, debounce, gridModel, issueTarget, nextIndex, pinsAfterConfirm, insertRow, deleteRow, parseClipboard, pasteBlock, startHistory, record, undo, redo, toCSV, moveSelection } from "./state";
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

describe("insertRow and deleteRow", () => {
  const t = [["h1", "h2", "h3"], ["a", "1"], ["b", "2", "3"]];
  it("inserts a blank row as wide as the widest row, after the given row", () => {
    const out = insertRow(t, 1);
    expect(out).toHaveLength(4);
    expect(out[2]).toEqual(["", "", ""]);
    expect(out[1]).toBe(t[1]);
  });
  it("leaves the original rows alone", () => {
    insertRow(t, 0); deleteRow(t, 1);
    expect(t).toHaveLength(3);
  });
  it("deletes one row and keeps the rest in order", () => {
    expect(deleteRow(t, 1)).toEqual([["h1", "h2", "h3"], ["b", "2", "3"]]);
  });
  it("ignores a row that is not there", () => {
    expect(deleteRow(t, 9)).toBe(t);
  });
});

describe("parseClipboard", () => {
  it("reads tab and newline separated text from a spreadsheet", () => {
    expect(parseClipboard("a\tb\r\nc\td\r\n")).toEqual([["a", "b"], ["c", "d"]]);
  });
  it("reads a single value as a one-cell block", () => {
    expect(parseClipboard("159")).toEqual([["159"]]);
  });
  it("keeps tabs and line breaks inside a quoted cell", () => {
    expect(parseClipboard('"x\ty"\tz\n"say ""hi"""\tq')).toEqual([["x\ty", "z"], ['say "hi"', "q"]]);
  });
  it("gives nothing for empty text", () => {
    expect(parseClipboard("")).toEqual([]);
  });
});

describe("pasteBlock", () => {
  it("writes the block from the chosen cell and grows the table to fit", () => {
    const out = pasteBlock([["a", "b"], ["c", "d"]], 1, 1, [["1", "2"], ["3", "4"]]);
    expect(out).toEqual([["a", "b"], ["c", "1", "2"], ["", "3", "4"]]);
  });
  it("does not change the original", () => {
    const t = [["a"]];
    pasteBlock(t, 0, 0, [["z"]]);
    expect(t).toEqual([["a"]]);
  });
});

describe("history", () => {
  const a = { rows: [["a"]], pins: {} }, b = { rows: [["b"]], pins: {} }, c = { rows: [["c"]], pins: { "1": "x" } };
  it("undoes and redoes through the changes, pins included", () => {
    let h = startHistory(a);
    h = record(h, b); h = record(h, c);
    h = undo(h); expect(h.present).toBe(b);
    h = undo(h); expect(h.present).toBe(a);
    h = redo(h); h = redo(h); expect(h.present).toBe(c);
  });
  it("does nothing past either end", () => {
    const h = startHistory(a);
    expect(undo(h)).toBe(h);
    expect(redo(h)).toBe(h);
  });
  it("forgets the redo path after a new change", () => {
    let h = record(record(startHistory(a), b), c);
    h = undo(h); h = record(h, a);
    expect(redo(h).present).toBe(a);
  });
  it("does not record a change that changed nothing", () => {
    const h = startHistory(a);
    expect(record(h, a)).toBe(h);
  });
  it("keeps only the latest 200 steps", () => {
    let h = startHistory({ rows: [["0"]], pins: {} });
    for (let i = 1; i <= 250; i++) h = record(h, { rows: [[String(i)]], pins: {} });
    expect(h.past).toHaveLength(200);
  });
});

describe("toCSV", () => {
  it("quotes cells with commas, quotes or line breaks and doubles inner quotes", () => {
    expect(toCSV([["a,b", 'say "hi"', "x\ny", "plain"]])).toBe('"a,b","say ""hi""","x\ny",plain\n');
  });
  it("writes ragged rows as they are and an empty table as nothing", () => {
    expect(toCSV([["a"], ["b", "c"]])).toBe("a\nb,c\n");
    expect(toCSV([])).toBe("");
  });
});

describe("moveSelection", () => {
  it("moves by one and stops at the edges", () => {
    expect(moveSelection({ row: 0, col: 0 }, -1, -1, 3, 4)).toEqual({ row: 0, col: 0 });
    expect(moveSelection({ row: 2, col: 3 }, 1, 1, 3, 4)).toEqual({ row: 2, col: 3 });
    expect(moveSelection({ row: 1, col: 1 }, 1, 0, 3, 4)).toEqual({ row: 2, col: 1 });
  });
  it("has no selection in an empty table", () => {
    expect(moveSelection({ row: 0, col: 0 }, 1, 0, 0, 0)).toBeNull();
  });
});

describe("gridModel while an edit waits to be checked", () => {
  const res = (): CheckResponse => ({
    header: 0, headings: [{ index: 0, raw: "Name", mapped: false }, { index: 1, raw: "N", code: "n", key: "n", mapped: true }] as never,
    rows: [{ index: 1, label: "a", recognised: true, cells: [{ raw: "a" }, { raw: "5", key: "n", status: "ok", value: 5 }] }] as never,
    records: [], issues: [], errors: 0, warnings: 0,
  });
  it("shows the text as edited, not as last checked", () => {
    const m = gridModel([["Name", "N"], ["a", "7"]], res(), true);
    expect(m.rows[0].cells[1].raw).toBe("7");
    expect(m.rows[0].cells[1].key).toBe("n");
  });
  it("shows the headings as edited too", () => {
    expect(gridModel([["Name", "Count"], ["a", "5"]], res(), true).headers).toEqual(["Name", "Count"]);
  });
  it("falls back to the raw rows after rows were added or removed", () => {
    const m = gridModel([["Name", "N"], ["a", "5"], ["b", "6"]], res(), false);
    expect(m.rows.map((r) => r.cells[0].raw)).toEqual(["a", "b"]);
    expect(m.rows[1].index).toBe(2);
  });
});
