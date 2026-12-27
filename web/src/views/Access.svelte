<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, perms, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Loading from "../ui/Loading.svelte";
  import Switch from "../ui/Switch.svelte";

  let { server }: { server: Server } = $props();

  interface Row {
    id: number;
    username: string;
    perms: string[];
  }
  let rows = $state<Row[] | null>(null);
  let error = $state("");

  async function load() {
    try {
      rows = await api<Row[]>("GET", `/servers/${server.id}/access`);
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(load);

  async function toggle(row: Row, perm: string, on: boolean) {
    let next = row.perms.filter((p) => p !== perm);
    if (on) next.push(perm);
    // Taking away "see" also takes away "change".
    if (!on && perm === "files_read") next = next.filter((p) => p !== "files_write");
    if (!on && perm === "console_view") next = next.filter((p) => p !== "console_send");
    row.perms = next; // shown at once, and put right by load() if refused
    try {
      await api("PUT", `/servers/${server.id}/access/${row.id}`, { perms: next });
      notify(t("access.saved", { name: row.username }));
    } catch (e) {
      notify(explain(e), true);
    }
    await load();
  }
</script>

<div class="stack">
  <p class="lead">{t("access.lead")}</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if rows?.length}
    <p class="note lead">{t("access.warn")}</p>
    {#each rows as row (row.id)}
      <fieldset>
        <legend>{row.username}</legend>
        {#each perms as p (p)}
          <Switch checked={row.perms.includes(p)} onchange={(on) => toggle(row, p, on)}>{t(`perm.${p}`)}</Switch>
        {/each}
      </fieldset>
    {/each}
  {:else if rows}
    <p class="soft">{t("access.none")}</p>
  {:else if !error}
    <Loading />
  {/if}
  <a class="button" href="#/users">{t("access.add")}</a>
</div>

<style>
  .lead {
    max-width: 44rem;
  }
  .button {
    justify-self: start;
  }
  fieldset {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
    gap: 0.8rem 1.5rem;
    margin: 0;
    padding: 1rem 0 0;
    border: 0;
    border-top: 1px solid var(--line);
  }
  legend {
    padding: 0 0.8rem 0 0;
    font-size: 1.1rem;
    font-weight: 700;
  }
</style>
