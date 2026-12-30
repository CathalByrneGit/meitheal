<script lang="ts">
  import { Button, Chip, DetailDrawer, EmptyState, Modal } from "@kenn-io/kit-ui";
  import { ApiError, check, exportFile, getPackage, read, type CheckRequest, type CheckResponse, type Info, type PackageDetail } from "./api";
  import { applyEdit, canExport, debounce, gridModel, pinsAfterConfirm, statusLabel } from "./state";
  import Grid from "./Grid.svelte";
  import Headings from "./Headings.svelte";
  import Issues from "./Issues.svelte";

  let { info, packageId, period }: { info: Info | null; packageId: string; period: string } = $props();

  let rows = $state.raw<string[][] | null>(null);
  let pins = $state.raw<Record<string, string>>({});
  let result = $state.raw<CheckResponse | null>(null);
  let detail = $state.raw<PackageDetail | null>(null);
  let message = $state("");
  let note = $state("");
  let fileName = $state("");
  let tables = $state.raw<string[][][]>([]);
  let tableIndex = $state(0);
  let dirty = $state(false);
  let reading = $state(false);
  let selected = $state<{ row: number; col: number } | null>(null);
  let draft = $state("");
  let pendingFile = $state<File | null>(null);
  let fileInput: HTMLInputElement;
  let seq = 0;

  const model = $derived(gridModel(rows ?? [], result));
  const cell = $derived(selected ? model.rows[selected.row]?.cells[selected.col] : undefined);
  const request = (): CheckRequest => ({ package: packageId, rows: rows ?? [], period, pin: pins });
  const exportable = $derived(canExport(result));
  const accept = $derived(info?.ocrkit ? ".csv,.txt,.png,.jpg,.jpeg,.pdf,.tif,.tiff" : ".csv,.txt");

  async function runCheck(req: CheckRequest) {
    const mine = ++seq;
    try {
      const r = await check(req);
      if (mine === seq) { result = r; message = ""; }
    } catch (e) {
      if (mine === seq) { result = null; message = (e as Error).message; }
    }
  }
  const schedule = debounce(runCheck, 150);

  // Every change to the table, a pin, the package or the period re-runs the whole check.
  $effect(() => {
    if (rows && packageId) schedule({ package: packageId, rows, period, pin: pins });
  });
  $effect(() => {
    if (!packageId) return;
    getPackage(packageId).then((d) => (detail = d), (e) => (message = e.message));
  });

  async function openFile(file: File) {
    reading = true;
    message = "";
    try {
      const res = await read(file);
      // Open the first table the package can find a header in.
      let first = 0;
      for (let i = 0; i < res.tables.length; i++) {
        try {
          await check({ package: packageId, rows: res.tables[i].rows, period, pin: {} });
          first = i;
          break;
        } catch { /* try the next table */ }
      }
      tables = res.tables.map((t) => t.rows);
      showTable(first);
      fileName = file.name;
      note = res.note ?? "";
    } catch (e) {
      message = (e as Error).message;
    } finally {
      reading = false;
    }
  }

  function showTable(i: number) {
    tableIndex = i;
    rows = tables[i];
    pins = {};
    dirty = false;
    selected = null;
  }

  function onPick() {
    const f = fileInput.files?.[0];
    fileInput.value = "";
    if (!f) return;
    if (dirty) pendingFile = f;
    else openFile(f);
  }

  function select(row: number, col: number) {
    selected = { row, col };
    draft = model.rows[row]?.cells[col]?.raw ?? "";
  }

  function applyDraft() {
    if (!rows || !selected) return;
    const row = model.rows[selected.row];
    rows = applyEdit(rows, row.index, selected.col, draft);
    dirty = true;
    selected = null;
  }

  function pin(index: number, code: string) {
    pins = pinsAfterConfirm(pins, index, code);
    dirty = true;
  }

  async function doExport(format: "jsonl" | "csv") {
    try {
      const { blob, filename } = await exportFile(request(), format);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = filename;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      message = e instanceof ApiError ? e.message : String(e);
    }
  }

  const whyNot = $derived(!result ? "Open a table first" : result.errors > 0 ? `Fix the ${result.errors} error(s) first` : "No records to export");
</script>

<section class="review">
  <div class="bar">
    <input bind:this={fileInput} type="file" {accept} onchange={onPick} hidden />
    <Button label="Open file…" tone="info" surface="solid" busy={reading} busyLabel="Reading…" onclick={() => fileInput.click()} />
    {#if fileName}<span class="muted">{fileName}</span>{/if}
    {#if note}<span class="muted">· {note}</span>{/if}
    {#if tables.length > 1}
      <span class="tables" role="group" aria-label="Tables found in the scan">
        {#each tables as _, i}
          <Button label="Table {i + 1}" size="sm" surface={i === tableIndex ? "solid" : "outline"} tone="info" onclick={() => showTable(i)} />
        {/each}
      </span>
    {/if}
    {#if info && !info.ocrkit}<span class="muted" title="Start with -ocrkit /path/to/ocrkit, or put ocrkit on PATH">· CSV only: ocrkit not found</span>{/if}
    <span class="spacer"></span>
    {#if result}
      <Chip tone={result.errors ? "danger" : "success"} uppercase={false}>{result.errors ? "✕" : "✓"} {result.errors} error{result.errors === 1 ? "" : "s"}</Chip>
      <Chip tone={result.warnings ? "warning" : "muted"} uppercase={false}>{result.warnings} warning{result.warnings === 1 ? "" : "s"}</Chip>
    {/if}
    <Button label="Export JSONL" disabled={!exportable} focusableWhenDisabled title={exportable ? "Download the checked records" : whyNot} onclick={() => doExport("jsonl")} />
    <Button label="Export CSV" disabled={!exportable} focusableWhenDisabled title={exportable ? "Download the cleaned table" : whyNot} onclick={() => doExport("csv")} />
  </div>

  {#if message}<div class="alert" role="alert">{message}</div>{/if}

  {#if !rows}
    <EmptyState title="No table loaded" description={info?.ocrkit ? "Open a CSV, or an image or PDF of a table." : "Open a CSV. Images and PDFs need ocrkit on PATH."} align="center" />
  {:else}
    {#if result && detail}
      <Headings headings={result.headings} codes={detail.codes} onpin={pin} />
    {/if}
    <div class="cols">
      <Grid {model} {selected} onselect={select} />
      {#if result}<Issues issues={result.issues} rows={result.rows} onselect={select} />{/if}
    </div>
  {/if}

  {#if selected && cell}
    <DetailDrawer title="Cell: {model.headers[selected.col] ?? 'column ' + (selected.col + 1)}" onclose={() => (selected = null)} width="360px">
      <dl>
        <dt>Row</dt><dd>{(model.rows[selected.row]?.index ?? 0) + 1}{model.rows[selected.row]?.entity ? " · " + model.rows[selected.row].entity : ""}</dd>
        <dt>Column key</dt><dd>{cell.key ?? "(none)"}</dd>
        <dt>Read as</dt><dd>{cell.value ?? "nothing"}</dd>
        <dt>State</dt><dd>{cell.status ? (statusLabel[cell.status] ?? cell.status) : "not a counted column"}</dd>
        {#if cell.note}<dt>Why</dt><dd>{cell.note}</dd>{/if}
      </dl>
      <label>
        Text in the table
        <input class="field" bind:value={draft} onkeydown={(e) => e.key === "Enter" && applyDraft()} />
      </label>
      {#snippet footer()}
        <Button label="Apply" tone="info" surface="solid" onclick={applyDraft} />
      {/snippet}
    </DetailDrawer>
  {/if}

  {#if pendingFile}
    <Modal title="Discard your edits?" onclose={() => (pendingFile = null)}>
      <p>Opening another file replaces the table and the changes you made to this one.</p>
      {#snippet footer()}
        <Button label="Keep editing" onclick={() => (pendingFile = null)} />
        <Button label="Discard and open" tone="danger" surface="solid" onclick={() => { const f = pendingFile!; pendingFile = null; openFile(f); }} />
      {/snippet}
    </Modal>
  {/if}
</section>

<style>
  .bar { display: flex; gap: 8px; align-items: center; margin-bottom: 10px; flex-wrap: wrap; }
  .spacer { flex: 1; }
  .tables { display: inline-flex; gap: 4px; }
  .alert { padding: 8px 10px; margin-bottom: 10px; border: 1px solid var(--accent-red); border-radius: 6px; background: color-mix(in srgb, var(--accent-red) 12%, transparent); }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 300px; gap: 12px; align-items: start; }
  @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } }
  dl { display: grid; grid-template-columns: 90px 1fr; gap: 4px 8px; margin: 0 0 12px; }
  dt { color: var(--text-muted); }
  dd { margin: 0; }
  label { display: grid; gap: 4px; }
</style>
