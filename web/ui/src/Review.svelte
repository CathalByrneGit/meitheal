<script lang="ts">
  import { Button, Chip, DetailDrawer, EmptyState, Modal, Notice, TextInput } from "@kenn-io/kit-ui";
  import Upload from "@lucide/svelte/icons/upload";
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
  let dragging = $state(false);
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

  function offer(f: File | undefined) {
    if (!f) return;
    if (dirty) pendingFile = f;
    else openFile(f);
  }
  function onPick() {
    const f = fileInput.files?.[0];
    fileInput.value = "";
    offer(f);
  }
  // Dropping a file anywhere on the screen opens it. Only file drags count, so
  // dragging text or a link over the page does nothing.
  const hasFiles = (e: DragEvent) => !!e.dataTransfer && [...e.dataTransfer.types].includes("Files");
  function onDragOver(e: DragEvent) {
    if (!hasFiles(e)) return;
    e.preventDefault();
    dragging = true;
  }
  function onDragLeave(e: DragEvent) {
    // relatedTarget is null when the drag leaves the window altogether.
    if (!e.relatedTarget) dragging = false;
  }
  function onDrop(e: DragEvent) {
    if (!hasFiles(e)) return;
    e.preventDefault();
    dragging = false;
    offer(e.dataTransfer?.files[0]);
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

<svelte:window ondragover={onDragOver} ondragleave={onDragLeave} ondrop={onDrop} />

<section class="review" class:dragging>
  <div class="bar">
    <input bind:this={fileInput} type="file" {accept} onchange={onPick} hidden />
    {#if rows}<Button label="Open another file…" tone="info" surface="outline" busy={reading} busyLabel="Reading…" onclick={() => fileInput.click()} />{/if}
    {#if fileName}<span class="muted">{fileName}</span>{/if}
    {#if note}<span class="muted">· {note}</span>{/if}
    {#if tables.length > 1}
      <span class="tables" role="group" aria-label="Tables found in the scan">
        {#each tables as _, i}
          <Button label="Table {i + 1}" size="sm" surface={i === tableIndex ? "solid" : "outline"} tone="info" onclick={() => showTable(i)} />
        {/each}
      </span>
    {/if}
    <span class="spacer"></span>
    {#if result}
      <Chip tone={result.errors ? "danger" : "success"} uppercase={false}>{result.errors ? "✕" : "✓"} {result.errors} error{result.errors === 1 ? "" : "s"}</Chip>
      <Chip tone={result.warnings ? "warning" : "muted"} uppercase={false}>{result.warnings} warning{result.warnings === 1 ? "" : "s"}</Chip>
    {/if}
    {#if rows}<Button label="Export JSONL" surface="outline" disabled={!exportable} focusableWhenDisabled title={exportable ? "Download the checked records" : whyNot} onclick={() => doExport("jsonl")} />
    <Button label="Export CSV" tone="success" surface="solid" disabled={!exportable} focusableWhenDisabled title={exportable ? "Download the cleaned table" : whyNot} onclick={() => doExport("csv")} />{/if}
  </div>

  {#if message}<div class="alert"><Notice tone="error" title="Could not use that" {message} actionLabel="Dismiss" onaction={() => (message = "")} /></div>{/if}

  {#if !rows}
    <div class="drop">
      <EmptyState title="Drop a table here" description={info?.ocrkit ? "A CSV, or a photo, scan or PDF of a table. Nothing leaves this computer." : "A CSV. Photos, scans and PDFs need ocrkit, which was not found on this computer (start with -ocrkit /path/to/ocrkit). Nothing leaves this computer."} align="center">
        {#snippet icon()}<Upload size={24} />{/snippet}
        <Button label="Choose a file…" tone="info" surface="solid" busy={reading} busyLabel="Reading…" onclick={() => fileInput.click()} />
      </EmptyState>
    </div>
  {:else}
    {#if result && detail}
      <Headings headings={result.headings} codes={detail.codes} onpin={pin} />
    {/if}
    <div class="cols">
      <div class="gridcol">
        <Grid {model} {selected} onselect={select} />
        <p class="legend" aria-label="Key to the cell marks"><span><b>↻</b> repaired from look-alike characters</span><span><b>∑</b> recovered from a total</span><span><b>✕</b> unreadable</span><span><b>–</b> blank, not zero</span></p>
      </div>
      {#if result}<Issues issues={result.issues} rows={result.rows} onselect={select} />{/if}
    </div>
  {/if}

  {#if selected && cell}
    <DetailDrawer title="Cell: {model.headers[selected.col] ?? 'column ' + (selected.col + 1)}" onclose={() => (selected = null)} width="360px">
      <div class="body">
      <dl>
        <dt>Row</dt><dd>{(model.rows[selected.row]?.index ?? 0) + 1}{model.rows[selected.row]?.entity ? " · " + model.rows[selected.row].entity : ""}</dd>
        <dt>Column key</dt><dd>{cell.key ?? "(none)"}</dd>
        <dt>Read as</dt><dd>{cell.value ?? "nothing"}</dd>
        <dt>State</dt><dd>{cell.status ? (statusLabel[cell.status] ?? cell.status) : "not a counted column"}</dd>
        {#if cell.note}<dt>Why</dt><dd>{cell.note}</dd>{/if}
      </dl>
      <label for="cell-text">Text in the table</label>
      <TextInput id="cell-text" block bind:value={draft} onkeydown={(e) => e.key === "Enter" && applyDraft()} />
      </div>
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
  .alert { margin-bottom: 10px; }
  .drop { border: 2px dashed var(--border-default); border-radius: var(--radius-md, 8px); padding: 48px 16px; margin-top: 8px; }
  .dragging .drop, .dragging .gridcol { outline: 2px dashed var(--accent-blue); outline-offset: 4px; background: color-mix(in srgb, var(--accent-blue) 6%, transparent); }
  .legend { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 6px 2px 0; color: var(--text-muted); font-size: 0.75rem; }
  .legend b { color: var(--text-primary); }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 300px; gap: 12px; align-items: start; }
  @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } }
  .body { padding: 14px 16px; }
  dl { display: grid; grid-template-columns: 90px 1fr; gap: 4px 8px; margin: 0 0 12px; }
  dt { color: var(--text-muted); }
  dd { margin: 0; }
  label { display: block; margin-bottom: 4px; }
</style>
