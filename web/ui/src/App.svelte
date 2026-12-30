<script lang="ts">
  import { onMount } from "svelte";
  import { TopBar, ThemeToggle, Chip, initTheme } from "@kenn-io/kit-ui";
  import { getInfo, type Info } from "./api";

  let info = $state<Info | null>(null);
  let error = $state("");

  onMount(() => {
    initTheme();
    getInfo().then((i) => (info = i), (e) => (error = e.message));
  });
</script>

<div class="shell">
  <TopBar tabs={[]} active="" ariaLabel="meitheal">
    {#snippet left()}
      <span class="brand"><span aria-hidden="true">◆</span> meitheal</span>
    {/snippet}
    {#snippet right()}
      {#if info}
        <span class="meta"><Chip size="xs" tone="muted" uppercase={false}>v{info.version}</Chip></span>
      {/if}
      <ThemeToggle size="sm" />
    {/snippet}
  </TopBar>
  <main>
    {#if error}<p role="alert">{error}</p>{:else if info}<p>{info.packages.length} package(s) loaded.</p>{/if}
  </main>
</div>
