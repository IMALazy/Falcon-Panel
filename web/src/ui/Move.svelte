<script lang="ts">
  import { api, explain, type Machine, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import Field from "./Field.svelte";
  import Select from "./Select.svelte";
  import Submit from "./Submit.svelte";

  let { server, machines, idle, onstart }: { server: Server; machines: Machine[]; idle: boolean; onstart: () => void } = $props();
  let to = $state("");
  let busy = $state(false);
  const others = $derived(machines.filter((m) => m.id !== server.node));

  async function move() {
    const name = others.find((m) => m.id === to)?.name ?? "";
    if ((await ask({ title: t("move.confirm", { server: server.name, name }), body: t("move.body"), action: t("move.go") })) === null) return;
    busy = true;
    try {
      await api("POST", `/servers/${server.id}/move`, { node: to });
      onstart();
    } catch (e) {
      notify(explain(e), true);
    }
    busy = false;
  }
</script>

<section class="stack">
  <div>
    <h2>{t("move.title")}</h2>
    <p class="soft">{t(idle ? "move.lead" : "move.offline", { name: server.node_name })}</p>
  </div>
  {#if idle}
    <Field id="move-to" label={t("new.machine")}>
      <Select id="move-to" bind:value={to} placeholder={t("move.pick")} options={others.map((m) => ({ value: m.id, label: m.online ? m.name : t("new.machine_off", { name: m.name }), disabled: !m.online }))} />
    </Field>
    <Submit type="button" class="" {busy} disabled={!to} onclick={move}>{t("move.go")}</Submit>
  {/if}
</section>

<style>
  section {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
  section > :global(.button) {
    justify-self: start;
  }
</style>
