<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { api, explain, isIdle, kindName, type Machine, type NodeInfo, type Server, type Status } from "../lib/api";
  import { go, notify, session } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import { ask } from "../lib/ask.svelte";
  import Submit from "../ui/Submit.svelte";
  import Alerts from "../ui/Alerts.svelte";
  import CopyServer from "../ui/CopyServer.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import Move from "../ui/Move.svelte";
  import ServerIcon from "../ui/ServerIcon.svelte";
  import PackSection from "./PackSection.svelte";
  import Props from "./Props.svelte";
  import Memory from "../ui/Memory.svelte";
  import VersionPicker from "../ui/VersionPicker.svelte";
  import Field from "../ui/Field.svelte";
  import NumberInput from "../ui/NumberInput.svelte";
  import RamLimit from "../ui/RamLimit.svelte";
  import Switch from "../ui/Switch.svelte";

  let { server, status, onchange, onclose }: { server: Server; status: Status | null; onchange: (s: Server) => void; onclose: () => void } = $props();

  // Edits start from the saved values and stay put while the page updates.
  const first = untrack(() => server);
  let name = $state(first.name);
  let memory = $state(first.memory_mb);
  let port = $state(first.port);
  let autoStart = $state(first.auto_start);
  let autoRestart = $state(first.auto_restart);
  let kind = $state(first.kind);
  let version = $state(first.version);
  let loader = $state(first.loader);
  let ram = $state<number | null>(first.mem_limit_mb || null);
  let total = $state(0);
  let node = $state.raw<NodeInfo | null>(null);
  let machines = $state.raw<Machine[]>([]);
  let cpu = $state<number | null>(first.cpu_limit || null);
  let disk = $state<number | null>(first.disk_mb ? Math.round(first.disk_mb / 1024) : null);
  let sleeps = $state(first.sleep_minutes > 0);
  let sleep = $state<number | null>(first.sleep_minutes || 15);
  const admin = !!session.user?.admin;
  const java = first.kind !== "bedrock" && first.kind !== "velocity";
  const num = (v: number | string | null) => (v === null || v === "" ? null : Number(v));
  let error = $state("");
  let busy = $state(false);

  const idle = $derived(isIdle(status));
  const installed = $derived({ kind: status?.kind ?? server.kind, version: [status?.version ?? server.version, status?.loader && t("stat.loader", { id: status.loader })].filter(Boolean).join(", ") });

  onMount(async () => {
    if (admin) api<Machine[]>("GET", "/nodes").then((m) => (machines = m), () => {});
    node = await api<NodeInfo>("GET", `/servers/${server.id}/node`).catch(() => null);
    total = Math.floor((node?.mem_total ?? 0) / 2 ** 20);
  });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      const body = { name, memory_mb: memory, port, auto_start: autoStart, auto_restart: autoRestart };
      const limits = admin ? { cpu_limit: cpu ?? 0, disk_mb: (disk ?? 0) * 1024, mem_limit_mb: ram ?? 0 } : {};
      const rest = java ? { sleep_minutes: sleeps ? (sleep ?? 15) : 0, lang: lang.value } : {};
      onchange(await api<Server>("PATCH", `/servers/${server.id}`, { ...body, ...limits, ...rest }));
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }

  async function install() {
    try {
      await api("POST", `/servers/${server.id}/install`, { kind, version, loader });
      onchange({ ...server, kind, version, loader });
      notify(t("settings.install_started"));
      onclose(); // the page behind shows how far it is
    } catch (e) {
      notify(explain(e), true);
    }
  }

  async function remove() {
    if ((await ask({ title: t("settings.delete_title", { name: server.name }), body: t("settings.delete_body"), action: t("settings.delete"), danger: true, mustType: server.name })) === null) return;
    try {
      await api("DELETE", `/servers/${server.id}`);
      notify(t("settings.deleted"));
      go("/");
    } catch (e) {
      notify(explain(e), true);
    }
  }
</script>

<div class="stack">
  <form onsubmit={save}>
    <h2>{t("settings.general")}</h2>
    <Field id="name" label={t("new.name")}>
      <input id="name" bind:value={name} required maxlength="50" />
    </Field>
    {#if server.kind !== "bedrock"}<Memory bind:value={memory} total={total || memory + 1024} />{/if}
    <Field id="port" label={t("new.port")}>
      <NumberInput id="port" min={1024} max={65535} required bind:value={() => port, (v) => (port = Number(v))} />
    </Field>
    <Switch bind:checked={autoStart}>{t("settings.auto_start")}<br /><span class="soft small">{t("settings.auto_start_hint")}</span></Switch>
    <Switch bind:checked={autoRestart}>{t("settings.auto_restart")}<br /><span class="soft small">{t("settings.auto_restart_hint")}</span></Switch>
    {#if java}
      <Switch bind:checked={sleeps}>{t("sleep.switch")}<br /><span class="soft small">{t("sleep.hint")}</span></Switch>
      {#if sleeps}
        <Field id="sleep" label={t("sleep.after")}>
          <NumberInput id="sleep" min={1} max={1440} required bind:value={() => sleep, (v) => (sleep = num(v))} />
        </Field>
      {/if}
    {/if}
    {#if admin}
      <Disclosure title={t("limit.title")}>
        <div class="stack">
          <Field id="cpu" label={t("limit.cpu")} hint={t(node && node.cpu_limit === false ? "limit.cpu_soft" : "limit.cpu_hint", { n: (node?.cpus ?? 1) * 100 })} warn={!!cpu && node?.cpu_limit === false}>
            <NumberInput id="cpu" by={10} min={10} max={(node?.cpus ?? 1024) * 100} bind:value={() => cpu, (v) => (cpu = num(v))} />
          </Field>
          <RamLimit bind:value={ram} memory={server.kind === "bedrock" ? 0 : memory} hard={node?.mem_limit !== false} />
          <Field id="disk" label={t("limit.disk")} hint={t("limit.disk_hint")}>
            <NumberInput id="disk" min={1} max={100000} bind:value={() => disk, (v) => (disk = num(v))} />
          </Field>
        </div>
      </Disclosure>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <Submit {busy} failed={!!error} told={t("app.saved")}>{t("app.save")}</Submit>
  </form>

  {#if server.kind !== "bedrock"}<ServerIcon {server} {status} />{/if}

  {#if server.kind !== "velocity"}<Props {server} running={status?.state === "running"} />{/if}

  <section class="stack">
    <div>
      <h2>{t("settings.version")}</h2>
      <p class="soft">{t("settings.version_now", { kind: kindName(installed.kind), version: installed.version })}</p>
    </div>
    {#if idle}
      <VersionPicker bind:kind bind:version bind:loader only={(k) => (["bedrock", "velocity"].includes(server.kind) ? k === server.kind : k !== "bedrock" && k !== "velocity")} />
      <p>{t("settings.version_warn")}</p>
      <button class="button" onclick={install} disabled={!version}>{t("settings.install", { kind: kindName(kind), version })}</button>
    {:else}
      <p>{t("settings.version_offline")}</p>
    {/if}
  </section>

  {#if server.perms.includes("addons") && java}<PackSection {server} {status} {idle} {onclose} />{/if}

  <Alerts id={server.id} />

  {#if admin}
    <section class="stack">
      <div>
        <h2>{t("copy.title")}</h2>
        <p class="soft">{t(idle ? "copy.about" : "copy.offline")}</p>
      </div>
      {#if idle}<Disclosure title={t("copy.open")}><CopyServer from={{ server: server.id }} name={server.name} kind={server.kind} memory={server.memory_mb} node={server.node} /></Disclosure>{/if}
    </section>
    {#if machines.length > 1}
      <Move
        {server}
        {machines}
        {idle}
        onstart={async () => {
          onchange(await api<Server>("GET", `/servers/${server.id}`));
          onclose();
        }}
      />
    {/if}
    <section class="stack">
      <div>
        <h2>{t("settings.delete")}</h2>
        <p>{t(idle ? "settings.delete_body" : "settings.delete_offline")}</p>
      </div>
      <button class="button danger" disabled={!idle} onclick={remove}>{t("settings.delete")}</button>
    </section>
  {/if}
</div>

<style>
  .stack {
    gap: 1.4rem;
  }
  .stack > .button {
    justify-self: start;
  }
  section {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
</style>
