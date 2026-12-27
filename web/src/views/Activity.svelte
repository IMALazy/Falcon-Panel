<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type Server } from "../lib/api";
  import { has, t, when, type Key } from "../lib/i18n.svelte";
  import Loading from "../ui/Loading.svelte";
  import Select from "../ui/Select.svelte";

  interface Entry {
    id: number;
    at: number;
    username: string;
    server_id: string;
    server_name: string;
    action: string;
    detail: string;
  }
  let list = $state.raw<Entry[]>([]);
  let servers = $state.raw<Server[]>([]);
  let server = $state("");
  let more = $state(false);
  let ready = $state(false);
  let error = $state("");

  async function load(older = false) {
    try {
      const before = older ? (list.at(-1)?.id ?? 0) : 0;
      const got = await api<Entry[]>("GET", `/activity?before=${before}&server=${server}`);
      list = older ? [...list, ...got] : got;
      more = got.length === 100;
      ready = true;
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(async () => {
    load();
    servers = await api<Server[]>("GET", "/servers").catch(() => []);
  });

  function text(e: Entry): string {
    const key = "act." + (e.action === "power" ? `power_${e.detail}` : e.action);
    // Backups are named after the moment they were made, in UTC.
    const m = e.action.startsWith("backup_") && /^(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)(\d\d)-/.exec(e.detail);
    const detail = m ? when(Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6])) : e.detail;
    return has(key) ? t(key as Key, { detail }) : `${e.action} ${e.detail}`;
  }
  const who = (e: Entry) => e.username || t(e.action === "login_failed" ? "log.someone" : "log.falcon");
</script>

<div class="page stack">
  <div class="top">
    <h1>{t("app.activity")}</h1>
    <div class="which"><Select label={t("log.filter")} bind:value={server} onchange={() => load()} options={[{ value: "", label: t("log.all") }, ...servers.map((s) => ({ value: s.id, label: s.name }))]} /></div>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !ready && !error}<Loading />{/if}
  {#if ready && !list.length}<p class="soft">{t("log.empty")}</p>{/if}
  <ul class="rows">
    {#each list as e (e.id)}
      <li>
        <p><strong>{who(e)}</strong> {text(e)}</p>
        <p class="small soft num">{e.server_name ? `${e.server_name}, ` : ""}<time datetime={new Date(e.at).toISOString()}>{when(e.at)}</time></p>
      </li>
    {/each}
  </ul>
  {#if more}<button class="button" onclick={() => load(true)}>{t("app.more")}</button>{/if}
</div>

<style>
  .which {
    width: min(100%, 16rem);
  }
  .stack > .button {
    justify-self: start;
  }
</style>
