<script lang="ts">
  import { Chip, EmptyState } from "@kenn-io/kit-ui";
  import type { Issue, RowResult } from "./api";
  import { issueTarget } from "./state";

  let { issues, rows, onselect }: {
    issues: Issue[];
    rows: RowResult[];
    onselect: (row: number, col: number) => void;
  } = $props();

  const sorted = $derived([...issues].sort((a, b) => (a.severity === b.severity ? 0 : a.severity === "error" ? -1 : 1)));
</script>

<section aria-label="Issues">
  <h2>Issues</h2>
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
  h2 { font-size: 0.8125rem; margin: 0 0 6px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; max-height: 62vh; overflow: auto; }
  li { display: grid; gap: 2px; padding: 6px 8px; border: 1px solid var(--border-muted); border-radius: 6px; background: var(--bg-surface); }
  button { all: unset; cursor: pointer; text-decoration: underline; text-underline-offset: 2px; }
  button:focus-visible { outline: 2px solid var(--accent-blue); }
  li :global(.kit-chip), li > :global(span:first-child) { justify-self: start; }
  .field { color: var(--text-muted); font-size: 0.75rem; }
</style>
