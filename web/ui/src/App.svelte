<script lang="ts">
  import { onMount } from "svelte";
  import { TopBar, ThemeToggle, Chip, SelectDropdown, TextInput, initTheme } from "@kenn-io/kit-ui";
  import { getInfo, type Info } from "./api";
  import Review from "./Review.svelte";
  import PackageView from "./PackageView.svelte";

  const tabs = [
    { id: "check", label: "Check" },
    { id: "package", label: "Package" },
  ];
  let active = $state(location.hash.slice(1) === "package" ? "package" : "check");
  $effect(() => {
    history.replaceState(null, "", "#" + active);
  });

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
  <TopBar {tabs} bind:active ariaLabel="meitheal sections">
    {#snippet left()}
      <span class="brand"><span aria-hidden="true">◆</span> meitheal</span>
    {/snippet}
    {#snippet right()}
      {#if info}
        <span class="meta">
          <SelectDropdown value={packageId} options={info.packages.map((p) => ({ value: p.id, label: `${p.name} ${p.version}` }))} onchange={(v) => (packageId = v)} title="Package: the rules for this return" />
          <TextInput size="sm" bind:value={period} placeholder="Period (2025)" ariaLabel="Period of this return, for example 2025" />
          {#if info.version !== "dev"}<Chip size="xs" tone="muted" uppercase={false}>v{info.version}</Chip>{/if}
        </span>
      {/if}
      <ThemeToggle size="sm" />
    {/snippet}
  </TopBar>
  <main>
    {#if error}
      <p role="alert">{error}</p>
    {:else}
      <!-- Both views stay mounted, so switching tabs keeps the table and the edits. -->
      <div hidden={active !== "check"}><Review {info} {packageId} {period} /></div>
      <div hidden={active !== "package"}><PackageView {packageId} /></div>
    {/if}
  </main>
</div>
