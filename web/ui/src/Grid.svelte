<script lang="ts">
  import { Tooltip } from "@kenn-io/kit-ui";
  import { cellIcon, cellTone, statusLabel, type GridModel } from "./state";

  let { model, selected, onselect }: {
    model: GridModel;
    selected: { row: number; col: number } | null;
    onselect: (row: number, col: number) => void;
  } = $props();

  // A column of counts (any cell with a package key) is numeric: right-align it.
  const numeric = $derived(Array.from({ length: Math.max(model.headers.length, ...model.rows.map((r) => r.cells.length), 0) }, (_, c) => model.rows.some((r) => !!r.cells[c]?.key)));
  const width = $derived(Math.max(model.headers.length, ...model.rows.map((r) => r.cells.length), 0));
</script>

<div class="wrap" role="region" aria-label="Table as read" tabindex="-1">
  <table>
    <thead>
      <tr>
        <th class="rownum" scope="col">#</th>
        {#each { length: width } as _, c}
          <th scope="col" class:num={numeric[c]}><Tooltip text={model.headers[c] ?? ""} focusable><span class="h">{model.headers[c] ?? ""}</span></Tooltip></th>
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each model.rows as row, r (row.index)}
        <tr class:unrecognised={!row.recognised} class:total={row.total}>
          <th class="rownum" scope="row" title={row.recognised ? (row.entity ?? "") : "Row not recognised as a known entity"}>{row.index + 1}</th>
          {#each { length: width } as _, c}
            {@const cell = row.cells[c]}
            {#if cell}
              {@const tone = cellTone(cell.status)}
              <td class="tone-{tone}" class:num={numeric[c]} class:selected={selected?.row === r && selected?.col === c}>
                <button type="button" onclick={() => onselect(r, c)}
                  aria-label="{model.headers[c] ?? 'column ' + (c + 1)}, row {row.index + 1}: {cell.raw || 'empty'}{cell.status ? ', ' + (statusLabel[cell.status] ?? cell.status) : ''}"
                  title={cell.note ?? ""}>
                  {#if cell.status && cell.status !== "ok"}<span class="icon" aria-hidden="true">{cellIcon(cell.status)}</span>{/if}
                  <span class="text">{cell.raw}</span>
                </button>
              </td>
            {:else}
              <td></td>
            {/if}
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .wrap { overflow: auto; max-height: 62vh; border: 1px solid var(--border-default); border-radius: 6px; background: var(--bg-surface); }
  table { border-collapse: collapse; width: 100%; font-variant-numeric: tabular-nums; }
  th, td { border-bottom: 1px solid var(--border-muted); padding: 0; text-align: left; white-space: nowrap; }
  thead th { position: sticky; top: 0; background: var(--bg-table-header, var(--bg-inset)); padding: 4px 8px; font-weight: 600; z-index: 1; }
  .num { text-align: right; }
  td.num button { justify-content: flex-end; }
  .h { display: block; max-width: 18ch; overflow: hidden; text-overflow: ellipsis; }
  .rownum { color: var(--text-muted); font-weight: 400; padding: 4px 8px; text-align: right; }
  td button { all: unset; display: flex; gap: 4px; align-items: center; box-sizing: border-box; width: 100%; padding: 4px 8px; cursor: pointer; }
  td button:hover { background: var(--bg-surface-hover); }
  td button:focus-visible { outline: 2px solid var(--accent-blue); outline-offset: -2px; }
  td.selected { box-shadow: inset 0 0 0 2px var(--accent-blue); }
  .tone-warning { background: color-mix(in srgb, var(--accent-amber) 18%, transparent); }
  .tone-info { background: color-mix(in srgb, var(--accent-blue) 16%, transparent); }
  .tone-danger { background: color-mix(in srgb, var(--accent-red) 20%, transparent); }
  .tone-danger .text { text-decoration: underline wavy var(--accent-red); }
  .icon { font-weight: 700; }
  tr.unrecognised { opacity: 0.6; }
  tr.total td, tr.total th { font-weight: 600; }
</style>
