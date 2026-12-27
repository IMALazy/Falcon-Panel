<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type NodeInfo, type Server } from "../lib/api";
  import { go } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Memory from "../ui/Memory.svelte";
  import VersionPicker from "../ui/VersionPicker.svelte";

  let name = $state(t("new.name_default"));
  let kind = $state("paper");
  let version = $state("");
  let memory = $state(2048);
  let port = $state<number | null>(null);
  let eula = $state(false);
  let total = $state(0);
  let error = $state("");
  let busy = $state(false);

  onMount(async () => {
    try {
      const n = await api<NodeInfo>("GET", "/node");
      total = Math.floor(n.mem_total / 2 ** 20);
      // A quarter of the machine, between 1 and 4 GB.
      memory = Math.min(4096, Math.max(1024, Math.floor(total / 4 / 512) * 512));
    } catch (e) {
      error = explain(e);
    }
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      const s = await api<Server>("POST", "/servers", { name, kind, version, memory_mb: memory, port: port ?? 0, accept_eula: eula });
      go(`/server/${s.id}`);
    } catch (e) {
      error = explain(e);
      busy = false;
    }
  }
</script>

<div class="page">
  <form class="narrow" onsubmit={submit}>
    <h1>{t("new.title")}</h1>
    <div class="field">
      <label for="name">{t("new.name")}</label>
      <input id="name" bind:value={name} required maxlength="50" aria-describedby="name-hint" />
      <p class="hint" id="name-hint">{t("new.name_hint")}</p>
    </div>
    <VersionPicker bind:kind bind:version />
    <Memory bind:value={memory} {total} />
    <details>
      <summary>{t("new.advanced")}</summary>
      <div class="field">
        <label for="port">{t("new.port")}</label>
        <input id="port" type="number" min="1024" max="65535" bind:value={port} aria-describedby="port-hint" />
        <p class="hint" id="port-hint">{t("new.port_hint")}</p>
      </div>
    </details>
    <label class="check">
      <input type="checkbox" bind:checked={eula} required />
      <span>{t("new.eula_before")} <a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer">{t("new.eula_link")}</a> {t("new.eula_after")}</span>
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button class="button main" disabled={busy || !version}>{busy ? t("new.busy") : t("new.submit")}</button>
  </form>
</div>

<style>
  summary {
    font-weight: 650;
    cursor: pointer;
  }
  details .field {
    margin-top: 1rem;
  }
</style>
