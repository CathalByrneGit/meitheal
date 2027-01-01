// Typed client for the meitheal JSON API. Field names match the Go structs.

export interface PackageInfo { id: string; name: string; version: string; description: string }
export interface Info { version: string; ocrkit: string; browser?: boolean; packages: PackageInfo[] }

export type CellStatus = "ok" | "blank" | "repaired" | "inferred" | "unreadable" | "";
export interface CellResult { raw: string; key?: string; status?: CellStatus; value?: number; note?: string }
export interface RowResult {
  index: number; label: string; entity?: string; entity_id?: string; total?: boolean;
  recognised: boolean; cells: CellResult[];
}
export interface HeadingResult {
  index: number; raw: string; code?: string; key?: string; mapped: boolean;
  fuzzy?: boolean; pinned?: boolean; score?: number;
}
export interface Issue { severity: "error" | "warning"; field: string; message: string }
export interface ReturnRecord {
  package: string; entity: string; entity_id: string; period?: string; total?: boolean;
  values: Record<string, number>; source?: string;
}
export interface CheckRequest { package: string; rows: string[][]; period: string; pin: Record<string, string> }
export interface CheckResponse {
  header: number; headings: HeadingResult[]; rows: RowResult[]; records: ReturnRecord[];
  issues: Issue[]; errors: number; warnings: number;
}
export interface PackageDetail {
  id: string; name: string; version: string; description: string; columns: string[];
  codes: { code: string; description: string }[];
  constraints: { id: string; type: string; severity: string; description?: string }[];
  notChecked: { id: string; reason: string }[];
  entities: string[];
}
export interface ReadResponse { kind: "csv" | "xlsx" | "ocr"; tables: { name?: string; rows: string[][] }[]; note?: string }

export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message); }
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, init);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, body.error ?? res.statusText);
  return body as T;
}

const json = (body: unknown): RequestInit => ({
  method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
});

export const getInfo = () => call<Info>("/api/info");
export const getPackage = (id: string) => call<PackageDetail>(`/api/packages/${encodeURIComponent(id)}`);
export const check = (req: CheckRequest) => call<CheckResponse>("/api/check", json(req));
export function read(file: File): Promise<ReadResponse> {
  const form = new FormData();
  form.set("file", file);
  return call<ReadResponse>("/api/read", { method: "POST", body: form });
}
export async function exportFile(req: CheckRequest, format: "jsonl" | "csv"): Promise<{ blob: Blob; filename: string }> {
  const res = await fetch("/api/export", json({ ...req, format }));
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new ApiError(res.status, body.error ?? res.statusText);
  }
  const m = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "");
  return { blob: await res.blob(), filename: m ? m[1] : `meitheal.${format}` };
}
