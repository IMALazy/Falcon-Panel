<script lang="ts">
  import { onMount } from "svelte";
  import { address, api, explain, kindName, type NodeInfo, type Server } from "../lib/api";
  import { session } from "../lib/app.svelte";
  import { bytes, t } from "../lib/i18n.svelte";
  import { power, tone } from "../ui/power";
  import Progress from "../ui/Progress.svelte";

  let servers = $state.raw<Server[] | null>(null);
  let node = $state.raw<NodeInfo | null>(null);
  let error = $state("");

  async function refresh() {
    try {
      [servers, node] = await Promise.all([api<Server[]>("GET", "/servers"), api<NodeInfo>("GET", "/node").catch(() => null)]);
      error = "";
    } catch (e) {
      error = explain(e);
    }
  }

  const several = $derived(new Set(servers?.map((s) => s.node)).size > 1);

  onMount(() => {
    refresh();
    const timer = setInterval(() => document.hidden || refresh(), 3000);
    return () => clearInterval(timer);
  });

  async function act(id: string, action: "start" | "stop") {
    await power(id, action);
    await refresh();
  }
</script>

<div class="page">
  <div class="top">
    <h1>{t("app.servers")}</h1>
    {#if session.user?.admin && servers?.length}<a class="button main" href="#/new">{t("list.create")}</a>{/if}
  </div>

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if servers?.length === 0}
    <div class="empty">
      <h2>{t("list.empty")}</h2>
      <p class="soft">{t("list.empty_lead")}</p>
      {#if session.user?.admin}<a class="button main" href="#/new">{t("list.create")}</a>{/if}
    </div>
  {:else if servers}
    <ul>
      {#each servers as s (s.id)}
        <li data-tone={tone(s.status?.state)}>
          <span class="feather" aria-hidden="true"></span>
          <div class="who">
            <a href="#/server/{s.id}">{s.name}</a>
            <p class="soft small">{kindName(s.kind)} {s.version}</p>
          </div>
          <div class="state">
            <strong>{t(s.status ? `state.${s.status.state}` : "state.unreachable")}</strong>
            {#if s.status?.progress ?? s.status?.backup ?? s.status?.task}
              <Progress value={(s.status?.progress ?? s.status?.backup ?? s.status?.task)!} />
            {:else if s.status?.players}
              <p class="soft small num">{t("list.players", s.status.players)}</p>
            {/if}
          </div>
          <div class="use small num">
            <p>{address(s)}{#if s.kind === "bedrock"}, {t("stat.port", { port: s.port }).toLowerCase()}{/if}</p>
            {#if several}<p class="soft">{s.node_name}</p>{/if}
            {#if s.status?.state === "running" && s.status.mem}
              <p class="soft">{t("list.memory", { used: bytes(s.status.mem) })}</p>
            {/if}
          </div>
          <div class="act">
            {#if !s.perms.includes("power")}{:else if s.status?.state === "offline" || s.status?.state === "crashed"}
              <button class="button" aria-label="{t('power.start')} {s.name}" onclick={() => act(s.id, "start")}>{t("power.start")}</button>
            {:else if s.status?.state === "running" || s.status?.state === "starting"}
              <button class="button" aria-label="{t('power.stop')} {s.name}" onclick={() => act(s.id, "stop")}>{t("power.stop")}</button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {:else if !error}
    <p role="status">{t("app.loading")}</p>
  {/if}

  {#if node && servers?.length && !several}
    <footer class="small soft num">
      <span class="label">{t("list.machine")}</span>
      <span>{t("list.machine_mem", { used: bytes(node.mem_used), total: bytes(node.mem_total) })}</span>
      <span>{t("list.machine_disk", { free: bytes(node.disk_free), total: bytes(node.disk_total) })}</span>
    </footer>
  {/if}
</div>

<style>
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 1.5rem;
  }
  ul {
    display: grid;
    gap: 0.75rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    --tone: var(--off-fill);
    --word: var(--soft);
    position: relative;
    display: grid;
    grid-template-columns: 56px minmax(9rem, 1.5fr) minmax(9rem, 1.2fr) minmax(9rem, 1fr) 8.5rem;
    align-items: center;
    gap: 0.5rem 1.25rem;
    min-height: 88px;
    padding-right: 1.25rem;
    background: var(--raised);
    border-radius: 0 6px 6px 0;
  }
  li[data-tone="run"] {
    --tone: var(--run-fill);
    --word: var(--run);
  }
  li[data-tone="busy"] {
    --tone: var(--busy-fill);
    --word: var(--busy);
  }
  li[data-tone="bad"] {
    --tone: var(--bad-fill);
    --word: var(--bad);
  }
  .feather {
    align-self: stretch;
    background: var(--tone);
    clip-path: polygon(0 0, 100% 0, 45% 100%, 0 100%);
    transition: background 0.3s;
  }
  .who a {
    font-size: 1.25rem;
    font-weight: 700;
    line-height: 1.3;
    text-decoration: none;
    overflow-wrap: anywhere;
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
  .state strong {
    color: var(--word);
  }
  .use {
    overflow-wrap: anywhere;
  }
  .act {
    position: relative;
    justify-self: end;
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
