<script lang="ts">
  import { onMount } from "svelte";
  import { address, api, explain, kindName, why, type Perm, type Server, type Status } from "../lib/api";
  import { notify, opened } from "../lib/app.svelte";
  import { recent } from "../lib/events";
  import { ago, bytes, duration, gb, has, lang, t, type Key } from "../lib/i18n.svelte";
  import { Live } from "../lib/live.svelte";
  import { ask } from "../lib/ask.svelte";
  import Copy from "../ui/Copy.svelte";
  import Console from "../ui/Console.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import Graph from "../ui/Graph.svelte";
  import Loading from "../ui/Loading.svelte";
  import { power, tone } from "../ui/power";
  import Progress from "../ui/Progress.svelte";
  import Tabs from "../ui/Tabs.svelte";
  import Tone from "../ui/Tone.svelte";
  import Access from "./Access.svelte";
  import Addons from "./Addons.svelte";
  import Backups from "./Backups.svelte";
  import Databases from "./Databases.svelte";
  import Files from "./Files.svelte";
  import Schedules from "./Schedules.svelte";
  import ServerSettings from "./ServerSettings.svelte";

  let { id, tab: wanted }: { id: string; tab: string } = $props();

  let server = $state.raw<Server | null>(null);
  let error = $state("");
  let live = $state.raw<Live | null>(null);
  let now = $state(Date.now());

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
        ["files", can("files_read")],
        ["backups", can("backups")],
        ["schedules", can("schedules")],
        ["databases", can("databases")],
        ["access", can("admin")],
        ["settings", can("settings")],
      ] as const
    )
      .filter(([, ok]) => ok)
      .map(([name]) => name),
  );
  const tab = $derived(tabs.find((x) => x === wanted) ?? "console");

  async function kill() {
    if (server && (await ask({ title: t("power.kill_title", { name: server.name }), body: t("power.kill_body"), action: t("power.kill"), danger: true })) !== null) power(id, "kill");
  }

  async function cancelBackup() {
    await api("POST", `/servers/${id}/backups/cancel`).catch((e) => notify(explain(e), true));
  }

  async function reinstall() {
    if (!server) return;
    try {
      await api("POST", `/servers/${id}/install`, { kind: server.kind, version: server.version });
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
        <h1>{server.name}</h1>
        <div class="state">
          <p class="state" role="status">
            <span class="chip"><Tone tone={tone(status?.state)} /><span>{t(status ? `state.${status.state}` : "state.unreachable")}</span></span>
            {#if away}<span class="soft">{away === "node" ? t("app.lost_node", { name: server.node_name }) : t("app.lost")}</span>{/if}
          </p>
          {#if away && live?.seen}<span class="soft num">{t("app.last_data", { ago: ago(now - live.seen) })}</span>{/if}
        </div>
      </div>
      <div class="power">
        {#if !can("power")}{:else if status?.state === "offline" || status?.state === "crashed"}
          <button class="button main" onclick={() => power(id, "start")}>{t("power.start")}</button>
        {:else if status?.state === "running" || status?.state === "starting"}
          {#if running}<button class="button" onclick={() => power(id, "restart")}>{t("power.restart")}</button>{/if}
          <button class="button main" onclick={() => power(id, "stop")}>{t("power.stop")}</button>
        {/if}
        {#if can("power") && (status?.state === "stopping" || status?.state === "starting")}
          <button class="button danger" onclick={kill}>{t("power.kill")}</button>
        {/if}
      </div>
    </div>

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
      <Tabs label={server.name} current={tab} tabs={tabs.map((name) => ({ id: name, href: `#/server/${id}/${name}`, label: t(name !== "addons" ? `tab.${name}` : ["paper", "purpur"].includes(status?.kind ?? server!.kind) ? "tab.plugins" : "tab.mods") }))} />
    </div>

    {#if tab === "addons"}
      <Addons {server} {status} />
    {:else if tab === "files"}
      <Files {server} {running} />
    {:else if tab === "backups"}
      <Backups {server} {status} />
    {:else if tab === "schedules"}
      <Schedules {server} />
    {:else if tab === "databases"}
      <Databases {server} />
    {:else if tab === "access"}
      <Access {server} />
    {:else if tab === "settings"}
      <ServerSettings {server} {status} onchange={(s) => (server = s)} />
    {:else if live}
      <div class="split">
        {#if can("console_view")}
          <Console {id} lines={live.lines} {running} starting={status?.state === "starting"} canSend={can("console_send")} full={can("files_read") && (status?.kind ?? server.kind) !== "bedrock" ? `#/server/${id}/files?path=logs&file=latest.log` : ""} />
        {:else}
          <p class="soft">{t("console.hidden")}</p>
        {/if}
        <aside>
          <div>
            <p class="soft">{t("stat.address")}</p>
            <p class="address"><strong>{address(server)}</strong> <Copy text={address(server)} /></p>
            {#if server.kind === "bedrock"}<p class="num">{t("stat.port", { port: server.port })}</p>{/if}
          </div>
          <div class="pair">
            <div>
              <p class="soft">{t("stat.players")}</p>
              <p class="big num">{status?.players ? `${status.players.online} / ${status.players.max}` : "–"}</p>
            </div>
            <div>
              <p class="soft">{t("stat.uptime")}</p>
              <p class="num">{status?.started_at ? duration(Math.max(0, now - status.started_at)) : "–"}</p>
            </div>
          </div>
          <Graph label={t("stat.cpu")} points={live.stats.map((s) => ({ t: s.t, v: s.cpu }))} end={past.end} {mark} max={100} format={(v) => `${Math.round(v)}%`} />
          <Graph
            label={t("stat.memory")}
            points={live.stats.map((s) => ({ t: s.t, v: s.mem }))}
            end={past.end}
            {mark}
            max={Math.max(server.memory_mb * 2 ** 20, ...live.stats.map((s) => s.mem))}
            format={bytes}
            note={server.kind === "bedrock" ? "" : t("stat.memory_of", { total: gb(server.memory_mb) })}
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
            <p>{kindName(status?.kind ?? server.kind)} {status?.version ?? server.version}{#if status?.java}, {t("stat.java", { n: status.java })}{/if}</p>
          </div>
        </aside>
      </div>
    {/if}
  {:else}
    <Loading />
  {/if}
</div>

<style>
  .head {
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
  .state {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  .chip {
    /* Black words need a lighter red, and a lighter grey in the dark. */
    --bad-fill: #ff8a82;
    --off-fill: #b9b9b6;
    position: relative;
    isolation: isolate;
    padding: 0.2rem 1.8rem 0.2rem 0.8rem;
    color: #000;
    font-weight: 700;
    clip-path: var(--cut);
  }
  .chip > span:last-child {
    position: relative;
  }
  .power {
    display: flex;
    flex-wrap: wrap;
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
    align-content: start;
    gap: 1.25rem;
  }
  .events {
    max-height: 16rem;
    margin: 0.4rem 0 0;
    padding: 0;
    overflow-y: auto;
    scrollbar-width: thin;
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
    font-size: 1.1rem;
    overflow-wrap: anywhere;
  }
  .address :global(.link) {
    font-size: 0.9rem;
    margin-left: 0.4rem;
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
