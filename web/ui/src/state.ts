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

// What the grid shows: the checked table, or the raw rows when the check failed
// (for example no header row was found) so the person can still see and fix it.
export function gridModel(rows: string[][], result: CheckResponse | null): GridModel {
  if (result) {
    return { headerIndex: result.header, headers: result.headings.map((h) => h.raw), rows: result.rows };
  }
  return {
    headerIndex: 0,
    headers: rows[0] ?? [],
    rows: rows.slice(1).map((cells, i) => ({ index: i + 1, label: cells[0] ?? "", recognised: true, cells: cells.map((raw) => ({ raw })) })),
  };
}

/** The issue to show after the current one: wraps round, and starts again
 * from the first when the list has shrunk under the cursor. -1 when empty. */
export function nextIndex(current: number, length: number): number {
  if (length <= 0) return -1;
  const next = current + 1;
  return next >= length ? 0 : next;
}
