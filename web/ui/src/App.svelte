<script lang="ts">
  import { onMount } from "svelte";
  import { TopBar, ThemeToggle, Chip, SelectDropdown, initTheme } from "@kenn-io/kit-ui";
  import { getInfo, type Info } from "./api";
  import Review from "./Review.svelte";

  let info = $state<Info | null>(null);
  let error = $state("");
  let packageId = $state("");
  let period = $state("");

  onMount(() => {
    initTheme();
    getInfo().then(
      (i) => {
        info = i;
        packageId = i.packages[0]?.id ?? "";
      },
      (e) => (error = e.message),
    );
  });
</script>

<div class="shell">
  <TopBar tabs={[]} active="" ariaLabel="meitheal">
    {#snippet left()}
      <span class="brand"><span aria-hidden="true">◆</span> meitheal</span>
    {/snippet}
    {#snippet right()}
      {#if info}
        <span class="meta">
          <SelectDropdown value={packageId} options={info.packages.map((p) => ({ value: p.id, label: `${p.name} ${p.version}` }))} onchange={(v) => (packageId = v)} title="Package: the rules for this return" />
          <input class="field" style="width: 7rem" placeholder="Period, e.g. 2025" aria-label="Period" bind:value={period} />
          <Chip size="xs" tone="muted" uppercase={false}>v{info.version}</Chip>
        </span>
      {/if}
      <ThemeToggle size="sm" />
    {/snippet}
  </TopBar>
  <main>
    {#if error}<p role="alert">{error}</p>{:else}<Review {info} {packageId} {period} />{/if}
  </main>
</div>
