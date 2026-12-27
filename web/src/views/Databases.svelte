<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type DatabaseHost, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import Submit from "../ui/Submit.svelte";
  import Copy from "../ui/Copy.svelte";
  import Loading from "../ui/Loading.svelte";
  import Select from "../ui/Select.svelte";
  import Field from "../ui/Field.svelte";

  let { server }: { server: Server } = $props();

  interface Database {
    id: number;
    host: string;
    name: string;
    username: string;
    password: string;
  }
  let list = $state.raw<Database[] | null>(null);
  let hosts = $state.raw<DatabaseHost[]>([]);
  let host = $state(0);
  let name = $state("");
  let error = $state("");
  let shown = $state<number[]>([]);
  let busy = $state(false);
  let creating = $state(false);

  const base = $derived(`/servers/${server.id}/databases`);

  async function load() {
    try {
      list = await api<Database[]>("GET", base);
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(async () => {
    load();
    hosts = await api<DatabaseHost[]>("GET", "/dbhosts").catch(() => []);
    host = hosts[0]?.id ?? 0;
  });

  async function run(job: () => Promise<unknown>, done: string) {
    busy = true;
    try {
      await job();
      notify(done);
    } catch (e) {
      notify(explain(e), true);
    }
    busy = false;
    await load();
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    creating = true;
    try {
      await api("POST", base, { host, name });
      name = "";
      notify(t("db.created"));
      await load();
    } catch (e) {
      error = explain(e);
    }
    creating = false;
  }

  async function rotate(d: Database) {
    if ((await ask({ title: t("db.rotate_title", { name: d.name }), body: t("db.rotate_body"), action: t("db.rotate") })) !== null) await run(() => api("POST", `${base}/${d.id}/password`), t("db.rotated"));
  }
  async function remove(d: Database) {
    if ((await ask({ title: t("db.delete_title", { name: d.name }), body: t("db.delete_body"), action: t("app.delete"), danger: true, mustType: d.name })) !== null) await run(() => api("DELETE", `${base}/${d.id}`), t("db.deleted"));
  }
</script>

<div class="stack">
  <p class="soft">{t("db.lead")}</p>
  {#if !list && !error}<Loading />{/if}
  {#if list?.length}
    <ul class="rows">
      {#each list as d (d.id)}
        {const open = $derived(shown.includes(d.id))}
        <li transition:row animate:flip={shift}>
          <dl>
            <dt>{t("db.host")}</dt>
            <dd class="mono">{d.host}</dd>
            <dt>{t("db.name")}</dt>
            <dd class="mono">{d.name}</dd>
            <dt>{t("field.username")}</dt>
            <dd class="mono">{d.username}</dd>
            <dt>{t("field.password")}</dt>
            <dd>
              <span class="mono">{open ? d.password : "••••••••••••"}</span>
              <button class="link small" onclick={() => (shown = open ? shown.filter((x) => x !== d.id) : [...shown, d.id])}>{t(open ? "db.hide" : "db.show")}</button>
              <Copy text={d.password} class="link small" />
            </dd>
          </dl>
          <div class="row">
            <button class="button small-button" disabled={busy} onclick={() => rotate(d)}>{t("db.rotate")}</button>
            <button class="button small-button danger" disabled={busy} onclick={() => remove(d)}>{t("app.delete")}</button>
          </div>
        </li>
      {/each}
    </ul>
  {:else if list && hosts.length}
    <p>{t("db.none")}</p>
  {/if}
  {#if list && !hosts.length}
    <p>{t("db.no_host")}</p>
  {:else if list}
    <form class="narrow" onsubmit={create}>
      <h2>{t("db.create")}</h2>
      {#if hosts.length > 1}
        <Field id="d-host" label={t("dbhost.title")}>
          <Select id="d-host" bind:value={host} options={hosts.map((h) => ({ value: h.id, label: h.name }))} />
        </Field>
      {/if}
      <Field id="d-name" label={t("db.name")} hint={t("db.name_hint")}>
        <input id="d-name" bind:value={name} required maxlength="24" autocapitalize="none" spellcheck="false" />
      </Field>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <Submit class="" busy={creating}>{t("db.create")}</Submit>
    </form>
  {/if}
</div>

<style>
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.25rem 1.2rem;
    margin: 0;
  }
  dt {
    color: var(--soft);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
