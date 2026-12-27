<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type NodeInfo, type Server } from "../lib/api";
  import { go } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { withPack } from "../lib/pack";
  import type { Project } from "../ui/Finder.svelte";
  import Memory from "../ui/Memory.svelte";
  import PackPicker from "../ui/PackPicker.svelte";
  import VersionPicker from "../ui/VersionPicker.svelte";

  let name = $state(t("new.name_default"));
  let named = $state(false); // the person typed a name of their own
  let from = $state<"empty" | "pack">("empty");
  let project = $state<Project | null>(null);
  let file = $state("");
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

  // Modpacks are hungrier than plain servers.
  function suggest() {
    if (total) memory = Math.max(memory, Math.min(6144, Math.floor(total / 2 / 512) * 512));
  }
  $effect(() => {
    if (project && !named) name = project.title.slice(0, 50);
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      const common = { name, memory_mb: memory, port: port ?? 0, accept_eula: eula };
      const p = project;
      const s =
        from === "pack" && p
          ? await withPack((skip) => api<Server>("POST", "/servers", { ...common, pack: { provider: p.provider, project: p.id, file, skip_missing: skip } }))
          : await api<Server>("POST", "/servers", { ...common, kind, version });
      if (s) return go(`/server/${s.id}`);
      busy = false;
    } catch (e) {
      error = explain(e);
      busy = false;
    }
  }
</script>

<div class="page">
  <form class="narrow" onsubmit={submit}>
    <h1>{t("new.title")}</h1>
    <fieldset>
      <legend class="label">{t("new.start")}</legend>
      <label class="check"><input type="radio" name="from" value="empty" bind:group={from} /> <span>{t("new.empty")}<br /><span class="soft small">{t("new.empty_about")}</span></span></label>
      <label class="check"><input type="radio" name="from" value="pack" bind:group={from} onchange={suggest} /> <span>{t("new.pack")}<br /><span class="soft small">{t("new.pack_about")}</span></span></label>
    </fieldset>
    {#if from === "pack"}
      <PackPicker bind:project bind:file />
    {:else}
      <VersionPicker bind:kind bind:version />
    {/if}
    <div class="field">
      <label for="name">{t("new.name")}</label>
      <input id="name" bind:value={name} oninput={() => (named = true)} required maxlength="50" aria-describedby="name-hint" />
      <p class="hint" id="name-hint">{t("new.name_hint")}</p>
    </div>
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
    <button class="button main" disabled={busy || (from === "pack" ? !file : !version)}>{busy ? t(from === "pack" ? "new.pack_busy" : "new.busy") : t("new.submit")}</button>
  </form>
</div>

<style>
  fieldset {
    display: grid;
    gap: 0.8rem;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 0.5rem;
  }
  input[type="radio"] {
    flex: none;
    width: 18px;
    height: 18px;
    margin: 3px 0 0;
  }
  summary {
    font-weight: 650;
    cursor: pointer;
  }
  details .field {
    margin-top: 1rem;
  }
</style>
