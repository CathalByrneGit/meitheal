<script lang="ts">
  import { Button, IconButton, Tooltip } from "@kenn-io/kit-ui";
  import X from "@lucide/svelte/icons/x";
  import Plus from "@lucide/svelte/icons/plus";
  import { cellIcon, cellTone, moveSelection, statusLabel, type GridModel } from "./state";

  export type Move = "down" | "right" | "left" | "none";
  type Cell = { row: number; col: number };

  let { model, selected, editing, onselect, onstartedit, oncommit, oncancel, onclear, onpaste, ondelete, onadd, onheadcommit }: {
    model: GridModel;
    selected: Cell | null;
    editing: (Cell & { text: string }) | null;
    onselect: (row: number, col: number) => void;
    onstartedit: (row: number, col: number, text: string) => void;
    oncommit: (row: number, col: number, text: string, move: Move) => void;
    oncancel: () => void;
    onclear: (row: number, col: number) => void;
    onpaste: (row: number, col: number, text: string) => void;
    ondelete: (rowIndex: number) => void;
    onadd: () => void;
    onheadcommit: (col: number, text: string) => void;
  } = $props();

  const width = $derived(Math.max(model.headers.length, ...model.rows.map((r) => r.cells.length), 0));
  // A column of counts (any cell with a package key) is numeric: right-align it.
  const numeric = $derived(Array.from({ length: width }, (_, c) => model.rows.some((r) => !!r.cells[c]?.key)));

  let wrap: HTMLDivElement;
  let draft = $state("");
  let headEdit = $state<{ col: number; text: string } | null>(null);

  $effect(() => { if (editing) draft = editing.text; });

  // Keep the keyboard on the selected cell: after a move, and after an edit ends.
  $effect(() => {
    if (!selected || editing || headEdit) return;
    wrap?.querySelector<HTMLButtonElement>(`button[data-r="${selected.row}"][data-c="${selected.col}"]`)?.focus();
  });

  function focusInput(node: HTMLInputElement) {
    node.focus();
    node.setSelectionRange(node.value.length, node.value.length);
  }

  function onCellKey(e: KeyboardEvent, r: number, c: number) {
    const arrows: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
    if (e.key in arrows) {
      e.preventDefault();
      const next = moveSelection({ row: r, col: c }, arrows[e.key][0], arrows[e.key][1], model.rows.length, width);
      if (next) onselect(next.row, next.col);
    } else if (e.key === "Enter" || e.key === "F2") {
      e.preventDefault();
      onstartedit(r, c, model.rows[r].cells[c]?.raw ?? "");
    } else if (e.key === "Delete" || e.key === "Backspace") {
      e.preventDefault();
      onclear(r, c);
    } else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      onstartedit(r, c, e.key);
    }
  }

  function onInputKey(e: KeyboardEvent, r: number, c: number) {
    if (e.key === "Enter") { e.preventDefault(); oncommit(r, c, draft, "down"); }
    else if (e.key === "Tab") { e.preventDefault(); oncommit(r, c, draft, e.shiftKey ? "left" : "right"); }
    else if (e.key === "Escape") { e.preventDefault(); oncancel(); }
  }

  function onPaste(e: ClipboardEvent) {
    if (editing || headEdit || !selected) return;
    const text = e.clipboardData?.getData("text/plain");
    if (!text) return;
    e.preventDefault();
    onpaste(selected.row, selected.col, text);
  }

  function endHeadEdit(commit: boolean) {
    const h = headEdit;
    headEdit = null;
    if (commit && h) onheadcommit(h.col, h.text);
  }
</script>

<div class="gridwrap">
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="wrap" role="region" aria-label="Table as read. Arrow keys move, Enter edits, Delete clears." bind:this={wrap} onpaste={onPaste}>
    <table>
      <thead>
        <tr>
          <th class="rownum" scope="col">#</th>
          {#each { length: width } as _, c}
            <th scope="col" class:num={numeric[c]}>
              {#if headEdit?.col === c}
                <input class="edit" aria-label="Heading text" bind:value={headEdit.text} use:focusInput
                  onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); endHeadEdit(true); } else if (e.key === "Escape") { e.preventDefault(); endHeadEdit(false); } }}
                  onblur={() => endHeadEdit(true)} />
              {:else}
                <Tooltip text={(model.headers[c] ?? "") + " (double-click to edit)"}>
                  <button type="button" class="h" aria-label="Heading: {model.headers[c] ?? 'empty'}. Press Enter to edit."
                    ondblclick={() => (headEdit = { col: c, text: model.headers[c] ?? "" })}
                    onkeydown={(e) => { if (e.key === "Enter" || e.key === "F2") { e.preventDefault(); headEdit = { col: c, text: model.headers[c] ?? "" }; } }}>{model.headers[c] ?? ""}</button>
                </Tooltip>
              {/if}
            </th>
          {/each}
          <th class="act" scope="col"><span class="sr">Row actions</span></th>
        </tr>
      </thead>
      <tbody>
        {#each model.rows as row, r (row.index)}
          <tr class:unrecognised={!row.recognised} class:total={row.total}>
            <th class="rownum" scope="row" title={row.recognised ? (row.entity ?? "") : "Row not recognised as a known entity"}>{row.index + 1}</th>
            {#each { length: width } as _, c}
              {@const cell = row.cells[c] ?? { raw: "" }}
              {@const tone = cellTone(cell.status)}
              {@const isSel = selected?.row === r && selected?.col === c}
              <td class="tone-{tone}" class:num={numeric[c]} class:selected={isSel}>
                {#if editing && editing.row === r && editing.col === c}
                  <input class="edit" class:num={numeric[c]} aria-label="Edit {model.headers[c] ?? 'column ' + (c + 1)}, row {row.index + 1}"
                    bind:value={draft} use:focusInput onkeydown={(e) => onInputKey(e, r, c)} onblur={() => oncommit(r, c, draft, "none")} />
                {:else}
                  <button type="button" data-r={r} data-c={c} tabindex={isSel || (!selected && r === 0 && c === 0) ? 0 : -1}
                    onclick={() => onselect(r, c)} onfocus={() => onselect(r, c)} ondblclick={() => onstartedit(r, c, cell.raw)} onkeydown={(e) => onCellKey(e, r, c)}
                    aria-label="{model.headers[c] ?? 'column ' + (c + 1)}, row {row.index + 1}: {cell.raw || 'empty'}{cell.status ? ', ' + (statusLabel[cell.status] ?? cell.status) : ''}"
                    title={cell.note ?? ""}>
                    {#if cell.status && cell.status !== "ok"}<span class="icon" aria-hidden="true">{cellIcon(cell.status)}</span>{/if}
                    <span class="text">{cell.raw}</span>
                  </button>
                {/if}
              </td>
            {/each}
            <td class="act">
              <IconButton ariaLabel="Delete row {row.index + 1}" title="Delete row {row.index + 1}" size="sm" tone="danger" onclick={() => ondelete(row.index)}><X size={14} /></IconButton>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  <div class="foot"><Button size="sm" onclick={onadd}><Plus size={14} /> Add row</Button></div>
</div>

<style>
  .wrap { overflow: auto; max-height: 62vh; border: 1px solid var(--border-default); border-radius: 6px; background: var(--bg-surface); }
  table { border-collapse: collapse; width: 100%; font-variant-numeric: tabular-nums; }
  th, td { border-bottom: 1px solid var(--border-muted); padding: 0; text-align: left; white-space: nowrap; }
  thead th { position: sticky; top: 0; background: var(--bg-table-header, var(--bg-inset)); padding: 4px 8px; font-weight: 600; z-index: 1; }
  .num { text-align: right; }
  td.num button { justify-content: flex-end; }
  .h { all: unset; display: block; max-width: 18ch; overflow: hidden; text-overflow: ellipsis; cursor: text; }
  .h:focus-visible { outline: 2px solid var(--accent-blue); outline-offset: 2px; }
  .rownum { color: var(--text-muted); font-weight: 400; padding: 4px 8px; text-align: right; }
  .act { width: 1%; padding: 0 4px; text-align: center; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  td button { all: unset; display: flex; gap: 4px; align-items: center; box-sizing: border-box; width: 100%; min-height: 26px; padding: 4px 8px; cursor: cell; }
  td button:hover { background: var(--bg-surface-hover); }
  td button:focus-visible { outline: 2px solid var(--accent-blue); outline-offset: -2px; }
  td.selected { box-shadow: inset 0 0 0 2px var(--accent-blue); }
  .edit { box-sizing: border-box; width: 100%; min-width: 6ch; height: 26px; padding: 4px 8px; font: inherit; color: var(--text-primary); background: var(--bg-surface); border: 2px solid var(--accent-blue); border-radius: 0; font-variant-numeric: tabular-nums; }
  .edit.num { text-align: right; }
  .tone-warning { background: color-mix(in srgb, var(--accent-amber) 18%, transparent); }
  .tone-info { background: color-mix(in srgb, var(--accent-blue) 16%, transparent); }
  .tone-danger { background: color-mix(in srgb, var(--accent-red) 20%, transparent); }
  .tone-danger .text { text-decoration: underline wavy var(--accent-red); }
  .icon { font-weight: 700; }
  tr.unrecognised { opacity: 0.6; }
  tr.total td, tr.total th { font-weight: 600; }
  .foot { margin-top: 6px; }
</style>
