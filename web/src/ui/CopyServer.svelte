<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { api, explain, type Machine, type Server } from "../lib/api";
  import { go } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Disclosure from "./Disclosure.svelte";
  import Field from "./Field.svelte";
  import Memory from "./Memory.svelte";
  import NumberInput from "./NumberInput.svelte";
  import Select from "./Select.svelte";
  import Submit from "./Submit.svelte";

  // Makes a new server out of another one, or out of a backup.
  let { from, name: was, kind = "", memory: had = 2048, node = "local" }: { from: { server: string; backup?: string }; name: string; kind?: string; memory?: number; node?: string } = $props();

  let name = $state(untrack(() => t("copy.name", { name: was }).slice(0, 50)));
  let memory = $state(untrack(() => had));
  let machine = $state(untrack(() => node));
  let port = $state<number | null>(null);
  let machines = $state.raw<Machine[]>([]);
  let error = $state("");
  let busy = $state(false);
  const here = $derived(machines.find((m) => m.id === machine));
  const total = $derived(Math.floor((here?.info?.mem_total ?? 0) / 2 ** 20));

  onMount(async () => {
    machines = await api<Machine[]>("GET", "/nodes").catch(() => []);
    if (machines.length && !machines.some((m) => m.id === machine && m.online)) machine = machines.find((m) => m.online)?.id ?? "local";
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      const s = await api<Server>("POST", "/servers", { from, name, node: machine, memory_mb: memory, port: port ?? 0 });
      return go(`/server/${s.id}`);
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<form onsubmit={submit}>
  <p class="soft">{t(from.backup ? "copy.lead_backup" : "copy.lead")}</p>
  <Field id="copy-name" label={t("new.name")}>
    <input id="copy-name" bind:value={name} required maxlength="50" />
  </Field>
  {#if machines.length > 1}
    <Field id="copy-machine" label={t("new.machine")}>
      <Select id="copy-machine" bind:value={machine} options={machines.map((m) => ({ value: m.id, label: m.online ? m.name : t("new.machine_off", { name: m.name }), disabled: !m.online }))} />
    </Field>
  {/if}
  {#if kind !== "bedrock"}<Memory bind:value={memory} total={total || memory + 1024} />{/if}
  <Disclosure title={t("new.advanced")}>
    <Field id="copy-port" label={t("new.port")} hint={t("new.port_hint")}>
      <NumberInput id="copy-port" min={1024} max={65535} bind:value={() => port, (v) => (port = v === null ? null : Number(v))} />
    </Field>
  </Disclosure>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <Submit {busy} wait={t("new.busy")}>{t("new.submit")}</Submit>
</form>
