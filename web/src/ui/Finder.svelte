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
    updated?: string;
  }
  // Modrinth writes its categories as "game-mechanics".
  export const readable = (s: string) => (s.charAt(0).toUpperCase() + s.slice(1)).replace(/-/g, " ");
</script>

<script lang="ts">
  import { onMount, tick, type Snippet } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify, session } from "../lib/app.svelte";
  import { date, lang, t } from "../lib/i18n.svelte";
  import CurseForgeKey from "./CurseForgeKey.svelte";
  import Pager from "./Pager.svelte";
  import Search from "./Search.svelte";
  import Segments from "./Segments.svelte";
  import Check from "./Check.svelte";
  import Cover from "./Cover.svelte";
  import Select from "./Select.svelte";
  import Loading from "./Loading.svelte";

  // Searches one of the sites. path is the search address without its query,
  // and groups that of the site's categories. With has, what is there already
  // can be left out. open is the page of a result inside Falcon.
  let { path, groups, label, has, open, actions }: { path: string; groups: string; label: string; has?: (p: Project) => boolean; open?: (p: Project) => string; actions: Snippet<[Project]> } = $props();

  let provider = $state<Project["provider"]>("modrinth");
  let query = $state("");
  let asked = $state("");
  let sort = $state("");
  let category = $state("");
  let categories = $state.raw<Record<string, { id: string; name: string }[]>>({}); // by site
  let hide = $state(false);
  let list = $state.raw<Project[] | null>(null);
  const shown = $derived(hide && has ? (list ?? []).filter((p) => !has(p)) : (list ?? []));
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
      const q = new URLSearchParams({ provider, q: asked, sort, category, offset: String((Math.max(1, to) - 1) * SIZE) });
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
  // Without them the search still works, so a failure only hides the choice.
  async function sortOut(of = provider) {
    if (categories[of]) return;
    const l = await api<{ id: string; name: string }[]>("GET", `${groups}?${new URLSearchParams({ provider: of })}`).catch(() => null);
    if (l) categories = { ...categories, [of]: l };
  }
  onMount(() => {
    check();
    load();
    sortOut();
  });

  function change() {
    editKey = false;
    category = ""; // each site has its own
    if (provider === "curseforge" && !hasKey) return;
    load();
    sortOut();
  }

  async function connected() {
    editKey = false;
    await check();
    load();
    sortOut();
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
    <div class="narrower">
      <Select
        label={t("addon.sort")}
        bind:value={sort}
        onchange={() => load()}
        options={[
          { value: "", label: t("addon.sort_best") },
          { value: "downloads", label: t("addon.sort_downloads") },
          { value: "updated", label: t("addon.sort_updated") },
          { value: "newest", label: t("addon.sort_newest") },
        ]}
      />
      {#if categories[provider]?.length}
        <Select label={t("addon.category")} bind:value={category} onchange={() => load()} options={[{ value: "", label: t("addon.category_all") }, ...categories[provider].map((c) => ({ value: c.id, label: readable(c.name) }))]} />
      {/if}
      {#if has}<Check bind:checked={hide}>{t("addon.hide_installed")}</Check>{/if}
    </div>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if list?.length === 0}<p class="soft">{t("addon.no_results")}</p>{/if}
    {#if list?.length}
      <p class="small soft num" tabindex="-1" bind:this={top}>{t("pager.range", { from: count((page - 1) * SIZE + 1), to: count((page - 1) * SIZE + list.length), total: count(total) })}</p>
      {#if !shown.length}<p class="soft">{t("addon.all_hidden")}</p>{/if}
      <ul class={["rows", { old: busy }]}>
        {#each shown as p (p.provider + p.id)}
          <li>
            <div class="what">
              <Cover src={p.icon} name={p.title} />
              <div>
                {#if open}<a href={open(p)}><strong>{p.title}</strong></a>{:else}<a href={p.page} target="_blank" rel="noreferrer"><strong>{p.title}</strong></a>{/if}
                <p class="small">{p.summary}</p>
                <p class="small soft num">{p.author ? `${t("addon.by", { author: p.author })}, ` : ""}{t("addon.downloads", { n: compact(p.downloads) })}{#if p.updated}, {t("addon.updated_on", { date: date(Date.parse(p.updated)) })}{/if}</p>
              </div>
            </div>
            {@render actions(p)}
          </li>
        {/each}
      </ul>
      {#if total > SIZE}<Pager {page} count={Math.ceil(total / SIZE)} disabled={busy} onchange={load} />{/if}
    {/if}
    {#if busy && !list}<Loading />{/if}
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
  .narrower {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem 1.2rem;
  }
  .narrower > :global(.select) {
    flex: 0 1 15rem;
    min-width: 0;
  }
  @media (max-width: 600px) {
    .narrower {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 0.6rem;
    }
    .narrower > :global(:last-child:not(.select)) {
      grid-column: 1 / -1;
    }
  }
  .what {
    display: flex;
    flex: 1 1 20rem;
    gap: 0.9rem;
  }
  .what > div {
    min-width: 0;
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
