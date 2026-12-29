<script lang="ts">
  import { onMount } from "svelte";
  import { address, api, explain, kindName, why, type Perm, type Server, type Status } from "../lib/api";
  import { notify, opened } from "../lib/app.svelte";
  import { recent } from "../lib/events";
  import { ago, bytes, duration, gb, has, lang, t, type Key } from "../lib/i18n.svelte";
  import { quietly } from "../lib/loading";
  import { Live } from "../lib/live.svelte";
  import Address from "../ui/Address.svelte";
  import Count from "../ui/Count.svelte";
  import Copy from "../ui/Copy.svelte";
  import Console from "../ui/Console.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import Graph from "../ui/Graph.svelte";
  import Icon from "../ui/Icon.svelte";
  import Loading from "../ui/Loading.svelte";
  import Players from "../ui/Players.svelte";
  import Popup from "../ui/Popup.svelte";
  import PowerButton from "../ui/PowerButton.svelte";
  import Progress from "../ui/Progress.svelte";
  import Tabs from "../ui/Tabs.svelte";
  import Ticks from "../ui/Ticks.svelte";
  import Access from "./Access.svelte";
  import Addons from "./Addons.svelte";
  import Backups from "./Backups.svelte";
  import Databases from "./Databases.svelte";
  import Proxy from "./Proxy.svelte";
  import Files from "./Files.svelte";
  import Schedules from "./Schedules.svelte";
  import ServerSettings from "./ServerSettings.svelte";

  let { id, tab: wanted }: { id: string; tab: string } = $props();

  let server = $state.raw<Server | null>(null);
  let error = $state("");
  let live = $state.raw<Live | null>(null);
  let now = $state(Date.now());
  let settings = $state(false);

  onMount(() => {
    let gone = false;
    api<Server>("GET", `/servers/${id}`)
      .then((s) => {
        if (gone) return;
        server = s;
        live = new Live(id);
      })
      .catch((e) => (error = explain(e)));
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => {
      gone = true;
      clearInterval(timer);
      live?.close();
    };
  });

  // A server on its way to another machine: look until it has arrived.
  const moving = $derived(server?.move && !server.move.error ? server.move : null);
  $effect(() => {
    if (!moving) return;
    const look = async () => {
      const s = await api<Server>("GET", `/servers/${id}`).catch(() => null);
      if (!s) return;
      if (server && s.node !== server.node) {
        live?.close();
        live = new Live(id);
        notify(t("move.done", { name: s.node_name }));
      }
      server = s;
    };
    const timer = setInterval(() => quietly(look), 2000);
    return () => clearInterval(timer);
  });

  $effect(() => {
    opened.name = server?.name ?? "";
    return () => (opened.name = "");
  });

  // The last known state says nothing about now once the machine is out of reach.
  const away = $derived(live && !live.connected ? live.away : null);
  const status = $derived<Status | null>(away === "node" ? null : (live?.status ?? server?.status ?? null));
  const past = $derived(recent(live?.lines ?? [], live?.stats ?? []));
  let marked = $state<number | null>(null);
  const mark = $derived(past.events.some((e) => e.t === marked) ? marked : null);
  $effect(() => {
    if (!away) return;
    now = Date.now();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  const running = $derived(status?.state === "running");
  const reason = $derived(status?.reason && has("reason." + status.reason) ? status.reason : null);

  const can = (p: Perm) => server?.perms.includes(p) ?? false;
  const tabs = $derived(
    (
      [
        ["console", true],
        ["addons", can("addons") && !["vanilla", "bedrock"].includes(status?.kind ?? server?.kind ?? "")],
        ["proxy", can("settings") && server?.kind === "velocity"],
        ["files", can("files_read")],
        ["backups", can("backups")],
        ["schedules", can("schedules")],
        ["databases", can("databases")],
        ["access", can("admin")],
      ] as const
    )
      .filter(([, ok]) => ok)
      .map(([name]) => name),
  );
  const tab = $derived(tabs.find((x) => x === wanted) ?? "console");

  async function cancelBackup() {
    await api("POST", `/servers/${id}/backups/cancel`).catch((e) => notify(explain(e), true));
  }

  async function reinstall() {
    if (!server) return;
    try {
      await api("POST", `/servers/${id}/install`, { kind: server.kind, version: server.version, loader: server.loader });
    } catch (e) {
      notify(explain(e), true);
    }
  }
</script>

<div class="page">
  {#if error}
    <p class="error" role="alert">{error}</p>
  {:else if server}
    <div class="head">
      <div class="title">
        <h1>{#if status?.icon}<img src="/api/servers/{id}/icon?v={status.icon}" alt="" width="40" height="40" />{/if}{server.name}</h1>
        {#if away}
          <p class="soft" role="status">{away === "node" ? t("app.lost_node", { name: server.node_name }) : t("app.lost")}</p>
          {#if live?.seen}<p class="soft num">{t("app.last_data", { ago: ago(now - live.seen) })}</p>{/if}
        {/if}
      </div>
      <div class="own">
        {#if can("settings")}
          <button class="icon framed" aria-label={t("tab.settings")} aria-haspopup="dialog" onclick={() => (settings = true)}><Icon name="gear" /></button>
        {/if}
        <PowerButton {id} name={server.name} {status} allowed={can("power")} />
      </div>
      <p class="unseen" role="status">{t(status ? `state.${status.state}` : "state.unreachable")}</p>
    </div>

    {#if moving}
      <div class="notice" role="status"><p>{t("move.now", { name: moving.to })}</p></div>
    {:else if server.move?.error}
      <div class="notice bad" role="alert"><p><strong>{t("move.failed", { name: server.move.to })}</strong> {why(server.move.error)}</p></div>
    {/if}
    {#if status?.progress}
      <div class="notice"><Progress value={status.progress} /></div>
    {:else if reason}
      <div class="notice bad" role="alert">
        <h2>{t(("reason." + reason) as Key)}</h2>
        <p>{t(`reason.${reason}_fix` as Key)}</p>
        {#if status?.detail}<p class="small mono">{status.detail}</p>{/if}
        {#if can("settings") && (reason === "install_failed" || reason === "interrupted")}
          <button class="button" onclick={reinstall}>{t("reason.retry")}</button>
        {/if}
      </div>
    {:else if status?.state === "asleep"}
      <div class="notice calm"><p>{t("sleep.now")}</p></div>
    {:else if status?.restart_needed}
      <div class="notice"><p>{t("restart_needed")}</p></div>
    {/if}

    {#if status?.task}<div class="notice"><Progress value={status.task} /></div>{/if}
    {#if status?.backup}
      <div class="notice">
        <Progress value={status.backup} />
        {#if can("backups")}<button class="link" onclick={cancelBackup}>{t("app.cancel")}</button>{/if}
      </div>
    {:else if status?.backup_error && status.backup_error !== "cancelled" && can("backups")}
      <div class="notice bad"><p><strong>{t("backups.failed")}.</strong> {why(status.backup_error)}</p></div>
    {/if}

    <div class="tabs">
      <Tabs label={server.name} current={tab} tabs={tabs.map((name) => ({ id: name, href: `#/server/${id}/${name}`, label: t(name !== "addons" ? `tab.${name}` : ["paper", "purpur", "velocity"].includes(status?.kind ?? server!.kind) ? "tab.plugins" : "tab.mods") }))} />
    </div>

    {#if tab === "addons"}
      <Addons {server} {status} canStop={can("power")} />
    {:else if tab === "files"}
      <Files {server} {running} />
    {:else if tab === "backups"}
      <Backups {server} {status} onchange={(s) => (server = s)} />
    {:else if tab === "proxy"}
      <Proxy {server} />
    {:else if tab === "schedules"}
      <Schedules {server} />
    {:else if tab === "databases"}
      <Databases {server} />
    {:else if tab === "access"}
      <Access {server} />
    {:else if live}
      <div class="split">
        {#if can("console_view")}
          <Console {id} lines={live.lines} {running} starting={status?.state === "starting"} canSend={can("console_send")} bedrock={server.kind === "bedrock"} full={can("files_read") && (status?.kind ?? server.kind) !== "bedrock" ? `#/server/${id}/files?path=logs&file=latest.log` : ""} />
        {:else}
          <p class="soft">{t("console.hidden")}</p>
        {/if}
        <aside>
          <div>
            <p class="soft">{t("stat.address")}</p>
            <p class="address"><strong><Address text={address(server)} /></strong><Copy picture text={address(server)} /></p>
            {#if server.kind === "bedrock"}<p class="num">{t("stat.port", { port: server.port })}</p>{/if}
          </div>
          <div class="pair">
            <div>
              <p class="soft">{t("stat.players")}</p>
              <p class="big num"><Count text={status?.players ? `${status.players.online} / ${status.players.max}` : "–"} /></p>
            </div>
            <div>
              <p class="soft">{t("stat.uptime")}</p>
              <p class="num">{status?.started_at ? duration(Math.max(0, now - status.started_at)) : "–"}</p>
            </div>
          </div>
          {#if running && status?.tick}<Ticks tick={status.tick} />{/if}
          {#if running && can("console_view") && status?.players?.online && server.kind !== "velocity"}<Players {id} count={status.players.online} lines={live.lines} bedrock={server.kind === "bedrock"} canAct={can("console_send")} />{/if}
          <Graph label={t("stat.cpu")} points={live.stats.map((s) => ({ t: s.t, v: s.cpu }))} end={past.end} {mark} max={100} format={(v) => `${Math.round(v)}%`} />
          <Graph
            label={t("stat.memory")}
            points={live.stats.map((s) => ({ t: s.t, v: s.mem }))}
            end={past.end}
            {mark}
            max={Math.max(Math.max(server.memory_mb, server.mem_limit_mb) * 2 ** 20, ...live.stats.map((s) => s.mem))}
            format={bytes}
            note={server.kind === "bedrock" ? (server.mem_limit_mb ? gb(server.mem_limit_mb) : "") : t(server.mem_limit_mb ? "stat.memory_limit" : "stat.memory_of", { total: gb(server.memory_mb), limit: gb(server.mem_limit_mb) })}
          />
          {#if past.events.length}
            <Disclosure title={t("stat.activity", { n: past.events.length })}>
              <p class="small soft">{t("stat.activity_lead")}</p>
              <ul class="events">
                {#each past.events as e (e.n)}
                  <li>
                    <button aria-pressed={mark === e.t} onclick={() => (marked = mark === e.t ? null : e.t)}>
                      <time class="num" datetime={new Date(e.t).toISOString()}>{new Date(e.t).toLocaleTimeString(lang.value)}</time>
                      <span>{has("sys." + e.s) ? t(("sys." + e.s) as Key) : e.s}</span>
                    </button>
                  </li>
                {/each}
              </ul>
            </Disclosure>
          {/if}
          <div>
            <p class="soft">{t("stat.version")}</p>
            <p>{kindName(status?.kind ?? server.kind)} {status?.version ?? server.version}{#if status?.loader}, {t("stat.loader", { id: status.loader })}{/if}{#if status?.java}, {t("stat.java", { n: status.java })}{/if}</p>
          </div>
        </aside>
      </div>
    {/if}
    {#if settings}
      <Popup wide title={t("settings.of", { name: server.name })} onclose={() => (settings = false)}>
        <ServerSettings {server} {status} onchange={(s) => (server = s)} onclose={() => (settings = false)} />
      </Popup>
    {/if}
  {:else}
    <Loading />
  {/if}
</div>

<style>
  .head {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 1rem 2rem;
  }
  .title {
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  h1 img {
    margin-right: 0.75rem;
    border-radius: 5px;
    vertical-align: -0.35rem;
    image-rendering: pixelated;
  }
  .own {
    display: flex;
    gap: 0.6rem;
  }
  .notice {
    display: grid;
    gap: 0.4rem;
    justify-items: stretch;
    margin-top: 1.5rem;
    padding: 1rem 1.25rem;
    background: var(--raised);
    border-left: 6px solid var(--busy-fill);
  }
  .notice.calm {
    border-color: var(--field);
  }
  .notice.bad {
    border-color: var(--bad-fill);
  }
  .notice .button {
    justify-self: start;
    margin-top: 0.5rem;
  }
  .mono {
    overflow-wrap: anywhere;
  }
  .notice .link {
    justify-self: start;
  }
  .tabs {
    margin: 1.5rem 0 1.25rem;
    border-bottom: 1px solid var(--line);
  }
  .tabs :global(nav) {
    overflow-x: auto;
    scrollbar-width: none;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 17rem;
    gap: 2rem;
  }
  aside {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: 1.25rem;
  }
  .events {
    max-height: 16rem;
    margin: 0.4rem 0 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  .events button {
    display: flex;
    gap: 0.75rem;
    width: 100%;
    min-height: 44px;
    align-items: center;
    padding: 0.35rem 0.6rem;
    border: 0;
    border-left: 4px solid transparent;
    background: none;
    color: inherit;
    font: inherit;
    font-size: 0.875rem;
    text-align: left;
    cursor: pointer;
  }
  .events button:focus-visible {
    outline-offset: -3px;
  }
  .events button:hover {
    background: var(--raised);
  }
  .events button[aria-pressed="true"] {
    border-color: var(--ink);
    background: var(--raised);
    font-weight: 650;
  }
  .address {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    margin: -0.4rem 0;
    font-size: 1.1rem;
  }
  .address strong {
    display: flex;
    min-width: 0;
  }
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
  }
  .big {
    font-size: 1.25rem;
    font-weight: 700;
  }
  @media (max-width: 900px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
