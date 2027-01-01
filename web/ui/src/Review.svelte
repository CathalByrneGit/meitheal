<script lang="ts">
  import { Button, Chip, EmptyState, Modal, Notice } from "@kenn-io/kit-ui";
  import Upload from "@lucide/svelte/icons/upload";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import Redo2 from "@lucide/svelte/icons/redo-2";
  import Download from "@lucide/svelte/icons/download";
  import { ApiError, check, exportFile, getPackage, read, type CheckRequest, type CheckResponse, type Info, type PackageDetail } from "./api";
  import { applyEdit, canExport, debounce, deleteRow, gridModel, insertRow, moveSelection, parseClipboard, pasteBlock, pinsAfterConfirm, record, redo, startHistory, statusLabel, toCSV, undo, type History } from "./state";
  import Grid, { type Move } from "./Grid.svelte";
  import Headings from "./Headings.svelte";
  import Issues from "./Issues.svelte";

  let { info, packageId, period }: { info: Info | null; packageId: string; period: string } = $props();

  // The table and the pinned headings change together, so undo takes both back.
  let hist = $state.raw<History>(startHistory({ rows: [], pins: {} }));
  let loaded = $state(false);
  let result = $state.raw<CheckResponse | null>(null);
  // Bumped when rows are added or removed: the last check's row numbers no longer
  // line up until the next check comes back.
  let structure = $state(0);
  let resultStructure = $state(0);
  let detail = $state.raw<PackageDetail | null>(null);
  let message = $state("");
  let note = $state("");
  let fileName = $state("");
  let tables = $state.raw<{ name?: string; rows: string[][] }[]>([]);
  // Edits made to the other tables of this file, kept while another is shown.
  let kept: Record<number, History> = {};
  let tableIndex = $state(0);
  let reading = $state(false);
  let selected = $state<{ row: number; col: number } | null>(null);
  let editing = $state<{ row: number; col: number; text: string } | null>(null);
  let pendingFile = $state<File | null>(null);
  let fileInput: HTMLInputElement;
  let dragging = $state(false);
  let seq = 0;

  const rows = $derived(loaded ? hist.present.rows : null);
  const pins = $derived(hist.present.pins);
  let keptDirty = $state(false);
  const dirty = $derived(hist.past.length > 0 || keptDirty);
  const model = $derived(gridModel(rows ?? [], result, resultStructure === structure));
  const width = $derived(Math.max(model.headers.length, ...model.rows.map((r) => r.cells.length), 0));
  const cell = $derived(selected ? model.rows[selected.row]?.cells[selected.col] : undefined);
  const request = (): CheckRequest => ({ package: packageId, rows: rows ?? [], period, pin: pins });
  const exportable = $derived(canExport(result) && resultStructure === structure);
  const accept = $derived(info?.ocrkit ? ".xlsx,.xlsm,.csv,.txt,.png,.jpg,.jpeg,.pdf,.tif,.tiff" : ".xlsx,.xlsm,.csv,.txt");

  // What the empty screen says: it depends on what this copy of meitheal can read.
  const intro = $derived(
    !info ? "Starting…"
    : info.browser ? "An Excel (.xlsx) or CSV file. The check runs inside this page and your file is not uploaded. Photos, scans and PDFs need the installed version of meitheal."
    : info.ocrkit ? "An Excel (.xlsx) or CSV file, or a photo, scan or PDF of a table. Nothing leaves this computer."
    : "An Excel (.xlsx) or CSV file. Photos, scans and PDFs need ocrkit, which was not found on this computer (start with -ocrkit /path/to/ocrkit). Nothing leaves this computer.",
  );

  async function runCheck(req: CheckRequest, forStructure: number) {
    const mine = ++seq;
    try {
      const r = await check(req);
      if (mine === seq) { result = r; resultStructure = forStructure; message = ""; }
    } catch (e) {
      if (mine === seq) { result = null; resultStructure = forStructure; message = (e as Error).message; }
    }
  }
  const schedule = debounce(runCheck, 150);

  // Every change to the table, a pin, the package or the period re-runs the whole check.
  $effect(() => {
    if (rows && packageId) schedule({ package: packageId, rows, period, pin: pins }, structure);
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
      tables = res.tables;
      kept = {};
      keptDirty = false;
      loaded = false;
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
    if (loaded) {
      if (i === tableIndex) return;
      kept[tableIndex] = hist;
    }
    tableIndex = i;
    hist = kept[i] ?? startHistory({ rows: tables[i].rows, pins: {} });
    keptDirty = Object.entries(kept).some(([k, h]) => +k !== i && h.past.length > 0);
    loaded = true;
    result = null;
    structure++;
    selected = null;
    editing = null;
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

  // ---- editing -------------------------------------------------------------
  function change(nextRows: string[][], nextPins = pins, structural = false) {
    hist = record(hist, { rows: nextRows, pins: nextPins });
    if (structural) structure++;
  }

  function select(row: number, col: number) {
    // Focusing a cell selects it, and selecting focuses it: stop when they agree.
    if (selected?.row === row && selected?.col === col) return;
    selected = { row, col };
  }
  function startEdit(row: number, col: number, text: string) {
    selected = { row, col };
    editing = { row, col, text };
  }
  function commit(row: number, col: number, text: string, move: Move) {
    if (!editing) return; // already committed or cancelled: the input's blur fires after both
    editing = null;
    const r = model.rows[row];
    if (r && rows && text !== (rows[r.index]?.[col] ?? "")) change(applyEdit(rows, r.index, col, text));
    const d = { down: [1, 0], right: [0, 1], left: [0, -1], none: [0, 0] }[move];
    selected = moveSelection({ row, col }, d[0], d[1], model.rows.length, width) ?? selected;
  }
  function clearCell(row: number, col: number) {
    const r = model.rows[row];
    if (r && rows && (rows[r.index]?.[col] ?? "") !== "") change(applyEdit(rows, r.index, col, ""));
  }
  function pasteAt(row: number, col: number, text: string) {
    const r = model.rows[row];
    const block = parseClipboard(text);
    if (!r || !rows || block.length === 0) return;
    const next = pasteBlock(rows, r.index, col, block);
    change(next, pins, next.length !== rows.length);
  }
  function removeRow(index: number) {
    if (!rows) return;
    change(deleteRow(rows, index), pins, true);
    editing = null;
    selected = selected ? { row: Math.max(0, Math.min(selected.row, model.rows.length - 2)), col: selected.col } : null;
  }
  function addRow() {
    if (!rows) return;
    change(insertRow(rows, rows.length - 1), pins, true);
    selected = { row: model.rows.length, col: 0 };
  }
  function commitHeading(col: number, text: string) {
    if (rows && text !== (rows[model.headerIndex]?.[col] ?? "")) change(applyEdit(rows, model.headerIndex, col, text));
  }
  function pin(index: number, code: string) {
    change(rows ?? [], pinsAfterConfirm(pins, index, code));
  }
  function stepHistory(fn: (h: History) => History) {
    const next = fn(hist);
    if (next === hist) return;
    hist = next;
    structure++;
    editing = null;
  }
  function onKeys(e: KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey) || !loaded) return;
    const t = e.target as HTMLElement | null;
    // While typing in a text box the browser's own undo applies to that box.
    if (t && ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName)) return;
    const k = e.key.toLowerCase();
    if (k === "z" && !e.shiftKey) { e.preventDefault(); stepHistory(undo); }
    else if (k === "y" || (k === "z" && e.shiftKey)) { e.preventDefault(); stepHistory(redo); }
  }

  function save(blob: Blob, name: string) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    URL.revokeObjectURL(url);
  }
  async function doExport(format: "jsonl" | "csv") {
    try {
      const { blob, filename } = await exportFile(request(), format);
      save(blob, filename);
    } catch (e) {
      message = e instanceof ApiError ? e.message : String(e);
    }
  }
  // The table as it stands now, edits included, whether or not it passes the checks.
  function downloadEdited() {
    if (!rows) return;
    const base = (fileName || "table").replace(/\.[^.]*$/, "");
    save(new Blob(["\uFEFF" + toCSV(rows)], { type: "text/csv;charset=utf-8" }), `${base}-edited.csv`);
  }

  const whyNot = $derived(!result ? "Open a table first" : result.errors > 0 ? `Fix the ${result.errors} error(s) first` : "No records to export");
</script>

<svelte:window ondragover={onDragOver} ondragleave={onDragLeave} ondrop={onDrop} onkeydown={onKeys} />

<section class="review" class:dragging>
  <div class="bar">
    <input bind:this={fileInput} type="file" {accept} onchange={onPick} hidden />
    {#if rows}<Button label="Open another file…" tone="info" surface="outline" busy={reading} busyLabel="Reading…" onclick={() => fileInput.click()} />{/if}
    {#if fileName}<span class="muted">{fileName}</span>{/if}
    {#if note}<span class="muted">· {note}</span>{/if}
    {#if tables.length > 1}
      <span class="tables" role="group" aria-label="Tables in this file">
        {#each tables as t, i}
          <Button label={t.name || `Table ${i + 1}`} size="sm" surface={i === tableIndex ? "solid" : "outline"} tone="info" onclick={() => showTable(i)} />
        {/each}
      </span>
    {/if}
    {#if rows}
      <span class="history" role="group" aria-label="Undo and redo">
        <Button size="sm" disabled={hist.past.length === 0} title="Undo (Ctrl+Z)" ariaLabel="Undo" onclick={() => stepHistory(undo)}><Undo2 size={14} /> Undo</Button>
        <Button size="sm" disabled={hist.future.length === 0} title="Redo (Ctrl+Y)" ariaLabel="Redo" onclick={() => stepHistory(redo)}><Redo2 size={14} /> Redo</Button>
      </span>
    {/if}
    <span class="spacer"></span>
    {#if result}
      <Chip tone={result.errors ? "danger" : "success"} uppercase={false}>{result.errors ? "✕" : "✓"} {result.errors} error{result.errors === 1 ? "" : "s"}</Chip>
      <Chip tone={result.warnings ? "warning" : "muted"} uppercase={false}>{result.warnings} warning{result.warnings === 1 ? "" : "s"}</Chip>
    {/if}
    {#if rows}
      <Button surface="outline" title="Save the table as you have it now, edits included, as a CSV. It does not need to pass the checks." onclick={downloadEdited}><Download size={14} /> Download as edited</Button>
      <Button label="Export JSONL" surface="outline" disabled={!exportable} focusableWhenDisabled title={exportable ? "Download the checked records" : whyNot} onclick={() => doExport("jsonl")} />
      <Button label="Export CSV" tone="success" surface="solid" disabled={!exportable} focusableWhenDisabled title={exportable ? "Download the cleaned table" : whyNot} onclick={() => doExport("csv")} />
    {/if}
  </div>

  {#if message}<div class="alert"><Notice tone="error" title="Could not use that" {message} actionLabel="Dismiss" onaction={() => (message = "")} /></div>{/if}

  {#if !rows}
    <div class="drop">
      <EmptyState title="Drop a table here" description={intro} align="center">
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
        <Grid {model} {selected} {editing} onselect={select} onstartedit={startEdit} oncommit={commit} oncancel={() => (editing = null)}
          onclear={clearCell} onpaste={pasteAt} ondelete={removeRow} onadd={addRow} onheadcommit={commitHeading} />
        <p class="selection" aria-live="polite">
          {#if selected && cell}
            <b>Row {(model.rows[selected.row]?.index ?? 0) + 1}{model.rows[selected.row]?.entity ? " · " + model.rows[selected.row].entity : ""}</b>
            · {model.headers[selected.col] ?? "column " + (selected.col + 1)}{cell.key ? " (" + cell.key + ")" : ""}
            · {cell.status ? (statusLabel[cell.status] ?? cell.status) : "not a counted column"}{cell.note ? ". " + cell.note : cell.status && cell.value != null ? ", read as " + cell.value : ""}
          {:else}
            Click a cell and type to change it. Enter or F2 edits, Tab moves right, Esc cancels, Delete clears. Paste from a spreadsheet to fill several cells.
          {/if}
        </p>
        <p class="legend" aria-label="Key to the cell marks"><span><b>↻</b> repaired from look-alike characters</span><span><b>∑</b> recovered from a total</span><span><b>✕</b> unreadable</span><span><b>–</b> blank, not zero</span></p>
      </div>
      {#if result}<Issues issues={result.issues} rows={result.rows} onselect={select} />{/if}
    </div>
  {/if}

  {#if pendingFile}
    <Modal title="Discard your edits?" onclose={() => (pendingFile = null)}>
      <p>Opening another file replaces the table and the changes you made to this one. "Download as edited" saves them first.</p>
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
  .tables, .history { display: inline-flex; flex-wrap: wrap; gap: 4px; }
  .alert { margin-bottom: 10px; }
  .drop { border: 2px dashed var(--border-default); border-radius: var(--radius-md, 8px); padding: 48px 16px; margin-top: 8px; }
  .dragging .drop, .dragging .gridcol { outline: 2px dashed var(--accent-blue); outline-offset: 4px; background: color-mix(in srgb, var(--accent-blue) 6%, transparent); }
  .selection { margin: 6px 2px 0; min-height: 1.4em; color: var(--text-secondary); font-size: 0.8125rem; }
  .selection b { color: var(--text-primary); }
  .legend { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 4px 2px 0; color: var(--text-muted); font-size: 0.75rem; }
  .legend b { color: var(--text-primary); }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 300px; gap: 12px; align-items: start; }
  @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } }
</style>
