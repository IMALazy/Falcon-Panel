<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { api, explain, kindName, type NodeInfo, type Server, type Status } from "../lib/api";
  import { go, notify, session } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { ask } from "../lib/ask.svelte";
  import PackSection from "./PackSection.svelte";
  import Props from "./Props.svelte";
  import Memory from "../ui/Memory.svelte";
  import VersionPicker from "../ui/VersionPicker.svelte";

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
  let total = $state(0);
  let error = $state("");
  let busy = $state(false);

  const idle = $derived(status?.state === "offline" || status?.state === "crashed" || status?.state === "install_failed");
  const installed = $derived({ kind: status?.kind ?? server.kind, version: status?.version ?? server.version });

  onMount(async () => {
    total = await api<NodeInfo>("GET", `/servers/${server.id}/node`).then((n) => Math.floor(n.mem_total / 2 ** 20), () => 0);
  });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      onchange(await api<Server>("PATCH", `/servers/${server.id}`, { name, memory_mb: memory, port, auto_start: autoStart, auto_restart: autoRestart }));
      notify(t("app.saved"));
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }

  async function install() {
    try {
      await api("POST", `/servers/${server.id}/install`, { kind, version });
      onchange({ ...server, kind, version });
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
    <div class="field">
      <label for="name">{t("new.name")}</label>
      <input id="name" bind:value={name} required maxlength="50" />
    </div>
    {#if server.kind !== "bedrock"}<Memory bind:value={memory} total={total || memory + 1024} />{/if}
    <div class="field">
      <label for="port">{t("new.port")}</label>
      <input id="port" type="number" min="1024" max="65535" required bind:value={port} />
    </div>
    <label class="check">
      <input type="checkbox" bind:checked={autoStart} />
      <span>{t("settings.auto_start")}<br /><span class="soft small">{t("settings.auto_start_hint")}</span></span>
    </label>
    <label class="check">
      <input type="checkbox" bind:checked={autoRestart} />
      <span>{t("settings.auto_restart")}<br /><span class="soft small">{t("settings.auto_restart_hint")}</span></span>
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button class="button main" disabled={busy}>{t("app.save")}</button>
  </form>

  <Props {server} running={status?.state === "running"} />

  <section class="stack">
    <div>
      <h2>{t("settings.version")}</h2>
      <p class="soft">{t("settings.version_now", { kind: kindName(installed.kind), version: installed.version })}</p>
    </div>
    {#if idle}
      <VersionPicker bind:kind bind:version only={(k) => (k === "bedrock") === (server.kind === "bedrock")} />
      <p>{t("settings.version_warn")}</p>
      <button class="button" onclick={install} disabled={!version}>{t("settings.install", { kind: kindName(kind), version })}</button>
    {:else}
      <p>{t("settings.version_offline")}</p>
    {/if}
  </section>

  {#if server.perms.includes("addons") && server.kind !== "bedrock"}<PackSection {server} {status} {idle} {onclose} />{/if}

  {#if session.user?.admin}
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
