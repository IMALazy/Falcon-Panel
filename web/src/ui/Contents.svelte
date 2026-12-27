<script lang="ts">
  import { matches } from "../lib/filter";
  import { bytes, t } from "../lib/i18n.svelte";
  import Search from "./Search.svelte";

  // What is inside a zip or a jar.
  let { entries }: { entries: { name: string; size: number }[] } = $props();
  const PAGE = 200;
  let query = $state("");
  let most = $state(PAGE);
  const found = $derived(entries.filter((e) => matches(query, e.name)));
</script>

<div class="top">
  <p class="soft num" role="status">{t("files.contents", { n: found.length })}</p>
  <div class="find"><Search label={t("files.contents_search")} bind:value={query} oninput={() => (most = PAGE)} /></div>
</div>
<ul class="mono">
  {#each found.slice(0, most) as e, i (i)}<li><span>{e.name}</span><span class="soft num">{bytes(e.size)}</span></li>{/each}
</ul>
{#if found.length > most}<button class="button" type="button" onclick={() => (most += PAGE)}>{t("files.contents_more", { n: found.length - most })}</button>{/if}

<style>
  .find {
    flex: 0 1 20rem;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 0.875rem;
  }
  li {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.4rem 0;
    border-bottom: 1px solid var(--line);
  }
  li > :first-child {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  li > :last-child {
    flex: none;
  }
  .button {
    justify-self: start;
  }
</style>
