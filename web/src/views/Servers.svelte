<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import { address, api, explain, kindName, type NodeInfo, type Server } from "../lib/api";
  import { session } from "../lib/app.svelte";
  import { matches } from "../lib/filter";
  import { bytes, t } from "../lib/i18n.svelte";
  import { quietly } from "../lib/loading";
  import { tone } from "../ui/power";
  import Address from "../ui/Address.svelte";
  import Count from "../ui/Count.svelte";
  import Popup from "../ui/Popup.svelte";
  import PowerButton from "../ui/PowerButton.svelte";
  import Progress from "../ui/Progress.svelte";
  import Search from "../ui/Search.svelte";
  import Loading from "../ui/Loading.svelte";
  import Tone from "../ui/Tone.svelte";
  import NewServer from "./NewServer.svelte";

  let servers = $state.raw<Server[] | null>(null);
  let node = $state.raw<NodeInfo | null>(null);
  let error = $state("");
  let creating = $state(false);

  async function refresh() {
    try {
      [servers, node] = await Promise.all([api<Server[]>("GET", "/servers"), api<NodeInfo>("GET", "/node").catch(() => null)]);
      error = "";
    } catch (e) {
      error = explain(e);
    }
  }

  const several = $derived(new Set(servers?.map((s) => s.node)).size > 1);

  // A short list is quicker to read than to search.
  const LONG = 8;
  let query = $state("");
  const shown = $derived(servers?.filter((s) => matches(query, s.name, several ? s.node_name : "")) ?? []);

  onMount(() => {
    refresh();
    const timer = setInterval(() => document.hidden || quietly(refresh), 3000);
    return () => clearInterval(timer);
  });
</script>

<div class="page">
  <div class="top">
    <h1>{t("app.servers")}</h1>
    {#if servers && (servers.length >= LONG || query)}<div class="find"><Search label={t("list.search")} bind:value={query} /></div>{/if}
    {#if session.user?.admin && servers?.length}<button class="button main" aria-haspopup="dialog" onclick={() => (creating = true)}>{t("list.create")}</button>{/if}
  </div>

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if servers?.length === 0}
    <div class="empty">
      <h2>{t("list.empty")}</h2>
      <p class="soft">{t("list.empty_lead")}</p>
      {#if session.user?.admin}<button class="button main" aria-haspopup="dialog" onclick={() => (creating = true)}>{t("list.create")}</button>{/if}
    </div>
  {:else if servers}
    {#if !shown.length}
      <p class="none" role="status">{t("list.no_match")} <button class="link" onclick={() => (query = "")}>{t("list.clear")}</button></p>
    {/if}
    <ul>
      {#each shown as s (s.id)}
        <li transition:row animate:flip={shift}>
          <span class="feather"><Tone tone={tone(s.status?.state)} /></span>
          <div class="who">
            <a href="#/server/{s.id}">{#if s.status?.icon}<img src="/api/servers/{s.id}/icon?v={s.status.icon}" alt="" width="28" height="28" />{/if}{s.name}</a>
            <p class="soft small">{kindName(s.kind)} {s.version}</p>
          </div>
          <div class="state">
            {#if s.status?.progress ?? s.status?.backup ?? s.status?.task}
              <Progress value={(s.status?.progress ?? s.status?.backup ?? s.status?.task)!} />
            {:else if s.status?.players}
              <p class="soft small num"><Count text={t("list.players", s.status.players)} /></p>
            {/if}
          </div>
          <div class="use small num">
            <p><Address text={address(s)} />{#if s.kind === "bedrock"}, {t("stat.port", { port: s.port }).toLowerCase()}{/if}</p>
            {#if several}<p class="soft">{s.node_name}</p>{/if}
            {#if s.status?.state === "running" && s.status.mem}
              <p class="soft">{t("list.memory", { used: bytes(s.status.mem) })}</p>
            {/if}
          </div>
          <div class="act">
            <PowerButton id={s.id} name={s.name} status={s.status} allowed={s.perms.includes("power")} onchange={refresh} />
          </div>
        </li>
      {/each}
    </ul>
  {:else if !error}
    <Loading />
  {/if}

  {#if node && servers?.length && !several}
    <footer class="small soft num">
      <span class="label">{t("list.machine")}</span>
      <span>{t("list.machine_mem", { used: bytes(node.mem_used), total: bytes(node.mem_total) })}</span>
      <span>{t("list.machine_disk", { free: bytes(node.disk_free), total: bytes(node.disk_total) })}</span>
    </footer>
  {/if}
</div>

{#if creating}<Popup wide title={t("new.title")} onclose={() => (creating = false)}><NewServer /></Popup>{/if}

<style>
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 1.5rem;
  }
  .top .find {
    flex: 0 1 20rem;
    margin-left: auto;
  }
  .none {
    margin-bottom: 1rem;
  }
  ul {
    display: grid;
    gap: 0.75rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 56px minmax(9rem, 1.5fr) minmax(9rem, 1fr) minmax(9rem, 1fr) 13rem;
    align-items: center;
    gap: 0.5rem 1.25rem;
    min-height: 88px;
    padding-right: 1.25rem;
    background: var(--raised);
    border-radius: 0 6px 6px 0;
  }
  .feather {
    position: relative;
    align-self: stretch;
    clip-path: polygon(0 0, 100% 0, 45% 100%, 0 100%);
  }
  .who a {
    font-size: 1.25rem;
    font-weight: 700;
    line-height: 1.3;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  .who img {
    margin-right: 0.6rem;
    border-radius: 4px;
    vertical-align: -0.4rem;
    image-rendering: pixelated;
  }
  /* The whole row opens the server; buttons sit above this layer. */
  .who a::after {
    content: "";
    position: absolute;
    inset: 0;
  }
  li:hover .who a {
    text-decoration: underline;
  }
  .use {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .act {
    position: relative;
    display: grid;
  }
  .empty {
    display: grid;
    gap: 0.5rem;
    justify-items: start;
    padding: 2.5rem 2.5rem 2.5rem 5rem;
    background: linear-gradient(105deg, var(--ink) 2.2rem, var(--raised) calc(2.2rem + 1px));
    border-radius: 0 6px 6px 0;
  }
  .empty .button {
    margin-top: 1rem;
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1.5rem;
    margin-top: 1.5rem;
  }
  @media (max-width: 820px) {
    .top .find {
      flex: 1 0 100%;
      order: 1;
    }
    li {
      grid-template-columns: 34px minmax(0, 1fr) auto;
      padding: 0 1rem 0 0;
      gap: 0.4rem 0.9rem;
    }
    .feather {
      grid-row: 1 / span 3;
    }
    .who {
      padding-top: 0.9rem;
    }
    .state,
    .use {
      grid-column: 2;
    }
    .use {
      padding-bottom: 0.9rem;
    }
    .act {
      grid-column: 3;
      grid-row: 1 / span 3;
    }
    .empty {
      padding: 2rem 1.25rem 2rem 4rem;
    }
  }
</style>
