<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type Machine, type Server } from "../lib/api";
  import { go } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { withPack } from "../lib/pack";
  import Check from "../ui/Check.svelte";
  import Choices from "../ui/Choices.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import Field from "../ui/Field.svelte";
  import type { Project } from "../ui/Finder.svelte";
  import Memory from "../ui/Memory.svelte";
  import NumberInput from "../ui/NumberInput.svelte";
  import PackPicker from "../ui/PackPicker.svelte";
  import Select from "../ui/Select.svelte";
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
  let machines = $state.raw<Machine[]>([]);
  let machine = $state("local");
  const here = $derived(machines.find((m) => m.id === machine));
  const total = $derived(Math.floor((here?.info?.mem_total ?? 0) / 2 ** 20));
  const bedrock = $derived(from === "empty" && kind === "bedrock");
  let error = $state("");
  let busy = $state(false);

  onMount(async () => {
    try {
      machines = await api<Machine[]>("GET", "/nodes");
      // A quarter of the machine, between 1 and 4 GB.
      memory = Math.min(4096, Math.max(1024, Math.floor(total / 4 / 512) * 512));
    } catch (e) {
      error = explain(e);
    }
  });

  // Modpacks are hungrier than plain servers.
  function suggest(what: string) {
    if (what === "pack" && total) memory = Math.max(memory, Math.min(6144, Math.floor(total / 2 / 512) * 512));
  }
  $effect(() => {
    if (project && !named) name = project.title.slice(0, 50);
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      const common = { node: machine, name, memory_mb: memory, port: port ?? 0, accept_eula: eula };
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
    <Choices
      label={t("new.start")}
      bind:value={from}
      onchange={suggest}
      options={[
        { value: "empty", label: t("new.empty"), about: t("new.empty_about") },
        { value: "pack", label: t("new.pack"), about: t("new.pack_about") },
      ]}
    />
    {#if from === "pack"}
      <PackPicker bind:project bind:file />
    {:else}
      <VersionPicker bind:kind bind:version />
    {/if}
    <Field id="name" label={t("new.name")} hint={t("new.name_hint")}>
      <input id="name" bind:value={name} oninput={() => (named = true)} required maxlength="50" />
    </Field>
    {#if machines.length > 1}
      <Field id="machine" label={t("new.machine")}>
        <Select id="machine" bind:value={machine} options={machines.map((m) => ({ value: m.id, label: m.online ? m.name : t("new.machine_off", { name: m.name }), disabled: !m.online }))} />
      </Field>
    {/if}
    {#if bedrock && here?.info && !here.info.bedrock}<p class="error">{t("new.bedrock_no")}</p>{/if}
    {#if !bedrock}<Memory bind:value={memory} {total} />{/if}
    <Disclosure title={t("new.advanced")}>
      <Field id="port" label={t("new.port")} hint={t("new.port_hint")}>
        <NumberInput id="port" min={1024} max={65535} bind:value={() => port, (v) => (port = v === null ? null : Number(v))} />
      </Field>
    </Disclosure>
    <Check bind:checked={eula} required>{t("new.eula_before")} <a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer">{t("new.eula_link")}</a> {t("new.eula_after")}</Check>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button class="button main" disabled={busy || (bedrock && !here?.info?.bedrock) || (from === "pack" ? !file : !version)}>{busy ? t(from === "pack" ? "new.pack_busy" : "new.busy") : t("new.submit")}</button>
  </form>
</div>
