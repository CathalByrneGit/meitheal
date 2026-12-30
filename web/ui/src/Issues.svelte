<script lang="ts">
  import { Button, Chip, EmptyState } from "@kenn-io/kit-ui";
  import type { Issue, RowResult } from "./api";
  import { issueTarget, nextIndex } from "./state";

  let { issues, rows, onselect }: {
    issues: Issue[];
    rows: RowResult[];
    onselect: (row: number, col: number) => void;
  } = $props();

  let cursor = $state(-1);
  function next() {
    cursor = nextIndex(cursor, sorted.length);
    const t = cursor >= 0 ? issueTarget(sorted[cursor], rows) : undefined;
    if (t) onselect(t.row, t.col);
  }
  const sorted = $derived([...issues].sort((a, b) => (a.severity === b.severity ? 0 : a.severity === "error" ? -1 : 1)));
</script>

<section aria-label="Issues">
  <div class="head"><h2>Issues{sorted.length ? ` (${sorted.length})` : ""}</h2>{#if sorted.length > 1}<Button label="Next issue" size="sm" onclick={next} />{/if}</div>
  {#if sorted.length === 0}
    <EmptyState title="Nothing to review" description="No errors or warnings." role="note" />
  {:else}
    <ul>
      {#each sorted as issue}
        {@const t = issueTarget(issue, rows)}
        <li>
          <Chip size="xs" tone={issue.severity === "error" ? "danger" : "warning"} uppercase={false}>{issue.severity === "error" ? "✕ error" : "⚠ warning"}</Chip>
          {#if t}
            <button type="button" onclick={() => onselect(t.row, t.col)}>{issue.message}</button>
          {:else}
            <span>{issue.message}</span>
          {/if}
          <span class="field">{issue.field}</span>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; }
  h2 { font-size: 0.8125rem; margin: 0; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; max-height: 62vh; overflow: auto; }
  li { display: grid; justify-items: start; gap: 2px; padding: 6px 8px; border: 1px solid var(--border-muted); border-radius: 6px; background: var(--bg-surface); }
  button { all: unset; cursor: pointer; text-decoration: underline; text-underline-offset: 2px; }
  button:focus-visible { outline: 2px solid var(--accent-blue); }
  .field { color: var(--text-muted); font-size: 0.75rem; }
</style>
