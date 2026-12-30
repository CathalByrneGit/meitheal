// Pure logic for the review screen, kept out of the components so it can be tested.
import type { CellResult, CellStatus, CheckResponse, Issue, RowResult } from "./api";

export type Tone = "neutral" | "info" | "warning" | "danger";

export function cellTone(status: CellStatus | undefined): Tone {
  switch (status) {
    case "repaired": return "warning";
    case "inferred": return "info";
    case "unreadable": return "danger";
    default: return "neutral";
  }
}

// A glyph for every state that needs review, so colour is never the only signal.
export function cellIcon(status: CellStatus | undefined): string {
  switch (status) {
    case "repaired": return "↻";
    case "inferred": return "∑";
    case "unreadable": return "✕";
    case "blank": return "–";
    default: return "";
  }
}

export const statusLabel: Record<string, string> = {
  ok: "read as written",
  blank: "blank (not zero)",
  repaired: "repaired: look-alike characters read as digits",
  inferred: "inferred from the arithmetic",
  unreadable: "not a number",
};

// Returns a new grid with one cell replaced; rows that did not change are shared.
export function applyEdit(rows: string[][], r: number, c: number, text: string): string[][] {
  const out = rows.slice();
  const row = (rows[r] ?? []).slice();
  while (row.length <= c) row.push("");
  row[c] = text;
  out[r] = row;
  return out;
}

export function pinsAfterConfirm(pins: Record<string, string>, index: number, code: string): Record<string, string> {
  return { ...pins, [String(index)]: code };
}

export function canExport(result: CheckResponse | null): boolean {
  return !!result && result.errors === 0 && result.records.length > 0;
}

// Finds the cell an issue is about. Issues about a cell have the field
// "<entity_id>/<column key>"; header and row issues are not about one cell.
export function issueTarget(issue: Issue, rows: RowResult[]): { row: number; col: number } | null {
  const slash = issue.field.indexOf("/");
  if (slash < 0) return null;
  const id = issue.field.slice(0, slash);
  const key = issue.field.slice(slash + 1);
  const row = rows.findIndex((r) => r.entity_id === id);
  if (row < 0) return null;
  const col = rows[row].cells.findIndex((c) => c.key === key);
  return col < 0 ? null : { row, col };
}

export function debounce<A extends unknown[]>(fn: (...args: A) => void, ms: number): (...args: A) => void {
  let t: ReturnType<typeof setTimeout> | undefined;
  return (...args: A) => {
    clearTimeout(t);
    t = setTimeout(() => fn(...args), ms);
  };
}

export interface GridRow { index: number; label: string; recognised: boolean; entity?: string; total?: boolean; cells: CellResult[] }
export interface GridModel { headerIndex: number; headers: string[]; rows: GridRow[] }

// What the grid shows. The text always comes from `rows`, so an edit appears at
// once; the checked state (status, key, notes) comes from the last check. While
// rows have been added or removed since that check (`usable` false) its row
// numbers no longer line up, so the raw rows are shown until the next check.
// With no check at all (for example no header row was found) the raw table is
// shown so the person can still see and fix it.
export function gridModel(rows: string[][], result: CheckResponse | null, usable = true): GridModel {
  const headerIndex = result?.header ?? 0;
  const headers = rows[headerIndex] ?? result?.headings.map((h) => h.raw) ?? [];
  if (result && usable) {
    return {
      headerIndex,
      headers,
      rows: result.rows.map((r) => ({
        ...r,
        cells: r.cells.map((c, ci) => ({ ...c, raw: rows[r.index]?.[ci] ?? c.raw })),
      })),
    };
  }
  return {
    headerIndex,
    headers,
    rows: rows.slice(headerIndex + 1).map((cells, i) => ({
      index: headerIndex + 1 + i,
      label: cells[0] ?? "",
      recognised: true,
      cells: cells.map((raw) => ({ raw })),
    })),
  };
}

const widest = (rows: string[][]) => rows.reduce((n, r) => Math.max(n, r.length), 0);

/** A blank row, as wide as the widest row, after row `after`. */
export function insertRow(rows: string[][], after: number): string[][] {
  const out = rows.slice();
  out.splice(after + 1, 0, Array<string>(widest(rows)).fill(""));
  return out;
}

export function deleteRow(rows: string[][], index: number): string[][] {
  if (index < 0 || index >= rows.length) return rows;
  return rows.filter((_, i) => i !== index);
}

/** Reads text copied from a spreadsheet: tabs between cells, line breaks between
 * rows, and "quoted" cells that may hold tabs, line breaks and doubled quotes. */
export function parseClipboard(text: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let quoted = false;
  let started = false;
  const endCell = () => { row.push(cell); cell = ""; started = false; };
  const endRow = () => { endCell(); rows.push(row); row = []; };
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') { cell += '"'; i++; }
      else if (ch === '"') quoted = false;
      else cell += ch;
    } else if (ch === '"' && !started) { quoted = true; started = true; }
    else if (ch === "\t") endCell();
    else if (ch === "\r") { if (text[i + 1] === "\n") i++; endRow(); }
    else if (ch === "\n") endRow();
    else { cell += ch; started = true; }
  }
  if (cell !== "" || row.length > 0 || started) endRow();
  return rows;
}

/** Writes a block of cells with its top-left corner at (r, c), growing the table. */
export function pasteBlock(rows: string[][], r: number, c: number, block: string[][]): string[][] {
  let out = rows;
  block.forEach((line, dr) => line.forEach((text, dc) => { out = applyEdit(out, r + dr, c + dc, text); }));
  return out;
}

export interface Snapshot { rows: string[][]; pins: Record<string, string> }
export interface History { past: Snapshot[]; present: Snapshot; future: Snapshot[] }
const MAX_UNDO = 200;

export const startHistory = (present: Snapshot): History => ({ past: [], present, future: [] });

export function record(h: History, next: Snapshot): History {
  if (next === h.present) return h;
  return { past: [...h.past, h.present].slice(-MAX_UNDO), present: next, future: [] };
}
export function undo(h: History): History {
  if (h.past.length === 0) return h;
  return { past: h.past.slice(0, -1), present: h.past[h.past.length - 1], future: [h.present, ...h.future] };
}
export function redo(h: History): History {
  if (h.future.length === 0) return h;
  return { past: [...h.past, h.present], present: h.future[0], future: h.future.slice(1) };
}

/** The table as a CSV file, written as it stands (ragged rows are not padded). */
export function toCSV(rows: string[][]): string {
  const q = (t: string) => (/[",\r\n]/.test(t) ? '"' + t.replace(/"/g, '""') + '"' : t);
  return rows.map((r) => r.map(q).join(",") + "\n").join("");
}

/** Moves a selection by (dr, dc), stopping at the edges. */
export function moveSelection(sel: { row: number; col: number }, dr: number, dc: number, rowCount: number, colCount: number): { row: number; col: number } | null {
  if (rowCount <= 0 || colCount <= 0) return null;
  return {
    row: Math.min(rowCount - 1, Math.max(0, sel.row + dr)),
    col: Math.min(colCount - 1, Math.max(0, sel.col + dc)),
  };
}

/** The issue to show after the current one: wraps round, and starts again
 * from the first when the list has shrunk under the cursor. -1 when empty. */
export function nextIndex(current: number, length: number): number {
  if (length <= 0) return -1;
  const next = current + 1;
  return next >= length ? 0 : next;
}
