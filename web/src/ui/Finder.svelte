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
  import { onMount, type Snippet } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify, session } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import CurseForgeKey from "./CurseForgeKey.svelte";

  // Searches one of the sites. path is the search address without its query.
  let { path, label, actions }: { path: string; label: string; actions: Snippet<[Project]> } = $props();

  let provider = $state<Project["provider"]>("modrinth");
  let query = $state("");
  let asked = $state("");
  let list = $state.raw<Project[] | null>(null);
  let total = $state(0);
  let error = $state("");
  let busy = $state(false);
  let hasKey = $state(true);
  let editKey = $state(false);

  let turn = 0;
  async function load(more = false) {
    const mine = ++turn;
    busy = true;
    error = "";
    if (!more) {
      asked = query;
      list = null;
    }
    try {
      const q = new URLSearchParams({ provider, q: asked, offset: String(more ? (list?.length ?? 0) : 0) });
      const r = await api<{ projects: Project[]; total: number }>("GET", `${path}?${q}`);
      if (mine !== turn) return;
      list = more ? [...(list ?? []), ...r.projects] : r.projects;
      total = r.total;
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

  const compact = (n: number) => new Intl.NumberFormat(lang.value, { notation: "compact", maximumFractionDigits: 1 }).format(n);
</script>

<div class="stack">
  <div class="bar" role="search">
    <input
      type="search"
      aria-label={label}
      placeholder={label}
      bind:value={query}
      onkeydown={(e) => {
        if (e.key !== "Enter") return;
        e.preventDefault(); // do not send a form around this
        load();
      }}
    />
    <select aria-label={t("addon.site")} bind:value={provider} onchange={change}>
      <option value="modrinth">Modrinth</option>
      <option value="curseforge">CurseForge</option>
    </select>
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
      <ul class="rows">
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
      {#if list.length < total}<button type="button" class="button more" disabled={busy} onclick={() => load(true)}>{t("app.more_results")}</button>{/if}
    {/if}
    {#if busy && !list}<p role="status">{t("app.loading")}</p>{/if}
    {#if provider === "curseforge" && session.user?.admin}<button type="button" class="link small" onclick={() => (editKey = true)}>{t("cf.change")}</button>{/if}
  {/if}
</div>

<style>
  .stack {
    gap: 1rem;
  }
  .bar {
    display: grid;
    grid-template-columns: 1fr auto auto;
    gap: 0.6rem;
  }
  .bar select {
    width: auto;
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
  .more,
  .link {
    justify-self: start;
  }
  @media (max-width: 560px) {
    .bar {
      grid-template-columns: 1fr auto;
    }
    .bar input {
      grid-column: 1 / -1;
    }
  }
</style>
