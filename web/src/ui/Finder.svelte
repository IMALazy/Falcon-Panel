<script lang="ts" module>
  export interface Project {
    provider: "modrinth" | "curseforge";
    id: string;
    title: string;
    summary: string;
    author: string;
    icon: string;
    page: string;
    downloads: number;
  }
</script>

<script lang="ts">
  import { onMount, tick, type Snippet } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify, session } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import { reveal } from "../lib/motion";
  import CurseForgeKey from "./CurseForgeKey.svelte";
  import Pager from "./Pager.svelte";
  import Search from "./Search.svelte";
  import Segments from "./Segments.svelte";
  import Skeleton from "./Skeleton.svelte";

  // Searches one of the sites. path is the search address without its query.
  let { path, label, actions }: { path: string; label: string; actions: Snippet<[Project]> } = $props();

  let provider = $state<Project["provider"]>("modrinth");
  let query = $state("");
  let asked = $state("");
  let list = $state.raw<Project[] | null>(null);
  let total = $state(0);
  let page = $state(1);
  let top = $state.raw<HTMLElement>();
  let error = $state("");
  let busy = $state(false);
  let hasKey = $state(true);
  let editKey = $state(false);

  let turn = 0;
  // Each site answers with this many at a time.
  const SIZE = 20;
  async function load(to = 0) {
    const mine = ++turn;
    busy = true;
    error = "";
    if (!to) {
      asked = query;
      list = null;
    }
    try {
      const q = new URLSearchParams({ provider, q: asked, offset: String((Math.max(1, to) - 1) * SIZE) });
      const r = await api<{ projects: Project[]; total: number }>("GET", `${path}?${q}`);
      if (mine !== turn) return;
      list = r.projects;
      total = r.total;
      page = to || 1;
      if (to) {
        await tick();
        top?.focus(); // the new page starts at its top
      }
    } catch (e) {
      if (mine !== turn) return;
      error = explain(e);
    }
    busy = false;
  }

  async function check() {
    hasKey = (await api<{ set: boolean }>("GET", "/curseforge").catch(() => ({ set: true }))).set;
  }
  onMount(() => {
    check();
    load();
  });

  function change() {
    editKey = false;
    if (provider === "modrinth" || hasKey) load();
  }

  async function connected() {
    editKey = false;
    await check();
    load();
  }

  async function disconnect() {
    try {
      await api("PUT", "/curseforge", { key: "" });
      notify(t("cf.removed"));
      hasKey = editKey = false;
    } catch (e) {
      notify(explain(e), true);
    }
  }

  const count = (n: number) => new Intl.NumberFormat(lang.value).format(n);
  const compact = (n: number) => new Intl.NumberFormat(lang.value, { notation: "compact", maximumFractionDigits: 1 }).format(n);
</script>

<div class="stack">
  <Segments
    label={t("addon.site")}
    bind:value={provider}
    onchange={change}
    options={[
      { value: "modrinth", label: "Modrinth" },
      { value: "curseforge", label: "CurseForge" },
    ]}
  />
  <div class="bar" role="search">
    <Search
      {label}
      bind:value={query}
      onkeydown={(e) => {
        if (e.key !== "Enter") return;
        e.preventDefault(); // do not send a form around this
        load();
      }}
    />
    <button type="button" class="button" onclick={() => load()}>{t("addon.search")}</button>
  </div>

  {#if provider === "curseforge" && (!hasKey || editKey)}
    {#if session.user?.admin}
      <CurseForgeKey onsaved={connected} />
      {#if hasKey}<button type="button" class="link" onclick={disconnect}>{t("cf.remove")}</button>{/if}
    {:else}
      <p>{t("cf.ask")}</p>
    {/if}
  {:else}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if list?.length === 0}<p class="soft">{t("addon.no_results")}</p>{/if}
    {#if list?.length}
      <p class="small soft num" tabindex="-1" bind:this={top}>{t("pager.range", { from: count((page - 1) * SIZE + 1), to: count((page - 1) * SIZE + list.length), total: count(total) })}</p>
      <ul class={["rows", { old: busy }]} in:reveal>
        {#each list as p (p.provider + p.id)}
          <li>
            <div class="what">
              {#if p.icon}<img src={p.icon} alt="" width="44" height="44" loading="lazy" />{:else}<span class="blank"></span>{/if}
              <div>
                <a href={p.page} target="_blank" rel="noreferrer"><strong>{p.title}</strong></a>
                <p class="small">{p.summary}</p>
                <p class="small soft num">{p.author ? `${t("addon.by", { author: p.author })}, ` : ""}{t("addon.downloads", { n: compact(p.downloads) })}</p>
              </div>
            </div>
            {@render actions(p)}
          </li>
        {/each}
      </ul>
      {#if total > SIZE}<Pager {page} count={Math.ceil(total / SIZE)} disabled={busy} onchange={load} />{/if}
    {/if}
    {#if busy && !list}<Skeleton rows={6} />{/if}
    {#if provider === "curseforge" && session.user?.admin}<button type="button" class="link small" onclick={() => (editKey = true)}>{t("cf.change")}</button>{/if}
  {/if}
</div>

<style>
  .stack {
    gap: 1rem;
  }
  .bar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.6rem;
  }
  .what {
    display: flex;
    flex: 1 1 20rem;
    gap: 0.9rem;
  }
  .what > div {
    min-width: 0;
  }
  img,
  .blank {
    flex: none;
    width: 44px;
    height: 44px;
    border-radius: 6px;
    background: var(--raised);
    object-fit: cover;
  }
  ul {
    transition: opacity var(--smooth);
  }
  .old {
    opacity: 0.45;
  }
  [tabindex] {
    scroll-margin-top: 1rem;
  }
  .link {
    justify-self: start;
  }
</style>
