<script lang="ts">
  import { MediaQuery } from "svelte/reactivity";
  import { t } from "../lib/i18n.svelte";
  import { marker } from "../lib/marker";
  import { pages } from "../lib/pages";
  import Icon from "./Icon.svelte";

  // Page numbers under a long list. The mark slides to the open page.
  let { page, count, disabled = false, onchange }: { page: number; count: number; disabled?: boolean; onchange: (page: number) => void } = $props();
  const wide = new MediaQuery("min-width: 640px");
  const row = $derived(pages(page, count, wide.current ? 9 : 5));

  function open(to: number) {
    if (!disabled && to !== page && to >= 1 && to <= count) onchange(to);
  }
</script>

<nav aria-label={t("pager.label")} aria-busy={disabled}>
  <button class="icon" type="button" aria-label={t("pager.back")} disabled={page <= 1} onclick={() => open(page - 1)}><Icon name="left" /></button>
  <div class="num" {@attach marker('[aria-current="page"]', [page, row])}>
    <span class="mark" aria-hidden="true"></span>
    {#each row as n, i (n || -i)}
      {#if n}<button type="button" aria-label={t("pager.page", { n })} aria-current={n === page ? "page" : undefined} onclick={() => open(n)}>{n}</button>{:else}<span class="gap" aria-hidden="true">…</span>{/if}
    {/each}
  </div>
  <button class="icon" type="button" aria-label={t("pager.next")} disabled={page >= count} onclick={() => open(page + 1)}><Icon name="right" /></button>
</nav>

<style>
  nav,
  div {
    display: flex;
    align-items: center;
  }
  div {
    position: relative;
  }
  div > button,
  .gap {
    position: relative;
    display: grid;
    place-items: center;
    min-width: 44px;
    height: 44px;
    padding: 0 0.4rem;
    border: 0;
    background: none;
    color: var(--soft);
    font: inherit;
    font-weight: 650;
  }
  div > button {
    border-radius: 6px;
    cursor: pointer;
    transition: color var(--smooth);
  }
  div > button:hover {
    color: var(--ink);
  }
  div > button[aria-current] {
    color: var(--on-ink);
  }
  .icon:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
  .mark {
    position: absolute;
    top: 4px;
    left: 0;
    width: var(--w);
    height: 36px;
    background: var(--ink);
    clip-path: polygon(8px 0, 100% 0, calc(100% - 8px) 100%, 0 100%);
    transform: translateX(var(--x));
  }
  div:global([data-none]) .mark {
    visibility: hidden;
  }
  div:global([data-ready]) .mark {
    transition:
      transform var(--smooth) var(--ease),
      width var(--smooth) var(--ease);
  }
</style>
