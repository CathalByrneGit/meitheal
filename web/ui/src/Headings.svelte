<script lang="ts">
  import { Button, Chip, SelectDropdown } from "@kenn-io/kit-ui";
  import type { HeadingResult } from "./api";

  let { headings, codes, onpin }: {
    headings: HeadingResult[];
    codes: { code: string; description: string }[];
    onpin: (index: number, code: string) => void;
  } = $props();

  const options = $derived([{ value: "", label: "Map to…" }, ...codes.map((c) => ({ value: c.code, label: c.code }))]);
  const toConfirm = $derived(headings.filter((h) => h.fuzzy && !h.pinned).length);
  const unmapped = $derived(headings.filter((h) => !h.mapped).length);
</script>

<section aria-label="Heading mapping">
  <p class="summary">
    {headings.length - unmapped} of {headings.length} headings mapped<!--
    -->{#if toConfirm}, <strong>{toConfirm} to confirm</strong>{/if}<!--
    -->{#if unmapped}, {unmapped} not mapped{/if}.
  </p>
  <ul class="strip">
    {#each headings as h (h.index)}
      <li>
        {#if h.mapped && h.fuzzy && !h.pinned}
          <Chip tone="warning" uppercase={false} title="Matched by similarity ({h.score?.toFixed(2)}). Confirm it, or choose another column.">
            ≈ {h.raw} → {h.key}
          </Chip>
          <Button label="Confirm" size="sm" tone="info" surface="soft" onclick={() => onpin(h.index, h.code ?? "")} />
        {:else if h.mapped}
          <Chip tone={h.pinned ? "info" : "success"} uppercase={false} title={h.pinned ? "Confirmed by you" : "Matched by a rule"}>
            {h.pinned ? "✓ " : ""}{h.raw}{h.key && h.key !== h.raw ? " → " + h.key : ""}
          </Chip>
        {:else}
          <Chip tone="muted" uppercase={false}>{h.raw || "(blank)"}</Chip>
          <SelectDropdown value="" {options} onchange={(v) => v && onpin(h.index, v)} title="Map this column to one the package knows" />
        {/if}
      </li>
    {/each}
  </ul>
</section>

<style>
  .summary { margin: 0 0 6px; color: var(--text-secondary); }
  .strip { list-style: none; margin: 0 0 10px; padding: 0; display: flex; flex-wrap: wrap; gap: 6px 12px; }
  li { display: inline-flex; align-items: center; gap: 4px; }
</style>
