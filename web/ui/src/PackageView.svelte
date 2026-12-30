<script lang="ts">
  import { Chip, EmptyState } from "@kenn-io/kit-ui";
  import { getPackage, type PackageDetail } from "./api";

  let { packageId }: { packageId: string } = $props();
  let detail = $state.raw<PackageDetail | null>(null);
  let error = $state("");

  $effect(() => {
    if (!packageId) return;
    error = "";
    getPackage(packageId).then((d) => (detail = d), (e) => (error = e.message));
  });
</script>

{#if error}
  <p role="alert">{error}</p>
{:else if !detail}
  <EmptyState title="No package loaded" align="center" />
{:else}
  <article>
    <h1>{detail.name} <Chip size="xs" tone="muted" uppercase={false}>v{detail.version}</Chip></h1>
    <p class="muted">{detail.description}</p>

    <h2>What it checks</h2>
    <table>
      <thead><tr><th>Rule</th><th>Kind</th><th>If it fails</th><th>What it means</th></tr></thead>
      <tbody>
        {#each detail.constraints as c}
          <tr>
            <td><code>{c.id}</code></td>
            <td>{c.type}</td>
            <td><Chip size="xs" tone={c.severity === "error" ? "danger" : "warning"} uppercase={false}>{c.severity === "error" ? "✕ error: blocks export" : "⚠ warning"}</Chip></td>
            <td>{c.description ?? ""}</td>
          </tr>
        {/each}
      </tbody>
    </table>

    <h2>Checks deliberately not made</h2>
    {#if detail.notChecked.length === 0}
      <p class="muted">None recorded.</p>
    {:else}
      <ul>
        {#each detail.notChecked as n}
          <li><code>{n.id}</code>: {n.reason}</li>
        {/each}
      </ul>
    {/if}

    <h2>Columns ({detail.columns.length})</h2>
    <p class="cols">{#each detail.columns as k}<code>{k}</code>{/each}</p>

    <h2>Known rows ({detail.entities.length})</h2>
    <p class="muted">{detail.entities.join(" · ")}</p>
  </article>
{/if}

<style>
  article { max-width: 70rem; }
  h1 { font-size: 1.125rem; margin: 0 0 4px; display: flex; gap: 8px; align-items: center; }
  h2 { font-size: 0.9rem; margin: 18px 0 6px; }
  table { border-collapse: collapse; width: 100%; background: var(--bg-surface); border: 1px solid var(--border-default); }
  th, td { text-align: left; padding: 5px 8px; border-bottom: 1px solid var(--border-muted); vertical-align: top; }
  th { background: var(--bg-table-header, var(--bg-inset)); }
  .cols { display: flex; flex-wrap: wrap; gap: 4px 10px; }
  code { font-family: "JetBrains Mono", ui-monospace, monospace; font-size: 0.75rem; }
</style>
