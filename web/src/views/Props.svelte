<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { has, t, type Key } from "../lib/i18n.svelte";
  import Field from "../ui/Field.svelte";
  import Loading from "../ui/Loading.svelte";
  import NumberInput from "../ui/NumberInput.svelte";
  import Select from "../ui/Select.svelte";
  import Switch from "../ui/Switch.svelte";

  let { server, running }: { server: Server; running: boolean } = $props();

  // Only settings the server itself has written are shown: Minecraft drops
  // and adds some between versions.
  const fields = [
    { key: "motd", type: "text" },
    { key: "server-name", type: "text" },
    { key: "server-public-ip", type: "text" },
    { key: "gamemode", type: "select", options: ["survival", "creative", "adventure", "spectator"] },
    { key: "difficulty", type: "select", options: ["peaceful", "easy", "normal", "hard"] },
    { key: "max-players", type: "number", min: 1, max: 1000 },
    { key: "view-distance", type: "number", min: 2, max: 32 },
    { key: "spawn-protection", type: "number", min: 0, max: 1000 },
    { key: "level-seed", type: "text" },
    { key: "default-player-permission-level", type: "select", options: ["visitor", "member", "operator"] },
    { key: "online-mode", type: "bool" },
    { key: "allow-list", type: "bool" },
    { key: "allow-cheats", type: "bool" },
    { key: "white-list", type: "bool" },
    { key: "pvp", type: "bool" },
    { key: "hardcore", type: "bool" },
    { key: "allow-flight", type: "bool" },
    { key: "enable-command-block", type: "bool" },
  ] as const;

  let saved = $state.raw<Record<string, string>>({});
  let values = $state<Record<string, string>>({});
  let ready = $state(false);
  let error = $state("");
  let busy = $state(false);

  const shown = $derived(fields.filter((f) => f.key in saved));
  const hint = (key: string) => (has(`props.${key}_hint`) ? t(`props.${key}_hint` as Key) : "");

  async function load() {
    try {
      saved = await api("GET", `/servers/${server.id}/props`);
      // Commented out in a fresh file, but the one thing a home server needs.
      if (server.kind === "bedrock") saved = { "server-public-ip": "", ...saved };
      values = { ...saved };
      ready = true;
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(load);

  async function save(e: SubmitEvent) {
    e.preventDefault();
    const changed = Object.fromEntries(shown.filter((f) => String(values[f.key]) !== saved[f.key]).map((f) => [f.key, String(values[f.key])]));
    busy = true;
    error = "";
    try {
      await api("PATCH", `/servers/${server.id}/props`, changed);
      notify(running ? `${t("app.saved")}. ${t("props.lead")}` : t("app.saved"));
      await load();
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<form onsubmit={save}>
  <div>
    <h2>{t("props.title")}</h2>
    <p class="soft">{t(ready && shown.length < 3 ? "props.first" : "props.lead")}</p>
  </div>
  {#each shown as f (f.key)}
    {#if f.type === "bool"}
      <Switch checked={values[f.key] === "true"} onchange={(on) => (values[f.key] = String(on))}>{t(`props.${f.key}`)}{#if hint(f.key)}<br /><span class="soft small">{hint(f.key)}</span>{/if}</Switch>
    {:else}
      <Field id="p-{f.key}" label={t(`props.${f.key}`)} hint={hint(f.key)}>
        {#if f.type === "select"}
          <Select id="p-{f.key}" bind:value={values[f.key]} options={[...((f.options as readonly string[]).includes(saved[f.key]) ? [] : [{ value: saved[f.key], label: saved[f.key] }]), ...f.options.map((o) => ({ value: o as string, label: t(`props.${o}`) }))]} />
        {:else if f.type === "number"}
          <NumberInput id="p-{f.key}" required min={f.min} max={f.max} bind:value={() => values[f.key], (v) => (values[f.key] = v === null ? "" : String(v))} />
        {:else}
          <input id="p-{f.key}" bind:value={values[f.key]} />
        {/if}
      </Field>
    {/if}
  {/each}
  {#if !ready && !error}<Loading />{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if shown.length}<button class="button" disabled={busy}>{t("props.save")}</button>{/if}
</form>

<style>
  form {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
</style>
