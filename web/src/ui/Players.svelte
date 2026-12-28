<script lang="ts">
  import { untrack } from "svelte";
  import { api, explain } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import { quietly } from "../lib/loading";
  import type { Line } from "../lib/live.svelte";
  import { kind } from "../lib/logs";
  import { menu, toggleMenu } from "../lib/menu.svelte";
  import { playerItems } from "../lib/players";
  import Icon from "./Icon.svelte";

  // Who is playing, as the server says. count and lines only tell when to ask
  // again, as every question leaves a line in the server's log file.
  let { id, count, lines, bedrock, canAct }: { id: string; count: number; lines: Line[]; bedrock: boolean; canAct: boolean } = $props();

  let names = $state.raw<string[] | null>(null);
  let error = $state("");
  let seen = untrack(() => lines.at(-1)?.n ?? -1);
  let moved = $state(0);
  $effect(() => {
    let change = false;
    for (let i = lines.length - 1; i >= 0 && lines[i].n > seen; i--) change ||= kind(lines[i]) === "players";
    seen = lines.at(-1)?.n ?? seen;
    if (change) untrack(() => moved++);
  });

  $effect(() => {
    void count;
    void moved;
    let stale = false;
    // Several often come or go at once.
    const load = async () => {
      try {
        const got = await api<string[]>("GET", `/servers/${id}/players`);
        if (!stale) [names, error] = [got, ""];
      } catch (e) {
        if (!stale) error = explain(e);
      }
    };
    const timer = setTimeout(() => quietly(load), 400);
    return () => ((stale = true), clearTimeout(timer));
  });
</script>

{#if names?.length}
  <ul aria-label={t("player.online")}>
    {#each names as name (name)}
      {const items = $derived(canAct ? playerItems(id, name, bedrock) : [])}
      <li>
        {#if items.length}
          <button type="button" aria-haspopup="menu" aria-expanded={menu.now?.label === name} onclick={(e) => toggleMenu(name, items, e.currentTarget)}><span>{name}</span><Icon name="more" size={16} /></button>
        {:else}<span class="plain">{name}</span>{/if}
      </li>
    {/each}
  </ul>
{:else if error && !names}
  <p class="small soft">{error}</p>
{/if}

<style>
  ul {
    max-height: 13.5rem;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  button,
  .plain {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    width: 100%;
    min-height: 44px;
    padding: 0 0.6rem;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 650;
    text-align: left;
  }
  .plain {
    min-height: 2rem;
    padding: 0;
  }
  span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button {
    margin: 0 -0.6rem;
    width: calc(100% + 1.2rem);
    cursor: pointer;
  }
  ul:has(button) {
    margin: 0 -0.6rem;
    padding: 0 0.6rem;
  }
  button:hover,
  button[aria-expanded="true"] {
    background: var(--raised);
  }
  button:focus-visible {
    outline-offset: -3px;
  }
</style>
