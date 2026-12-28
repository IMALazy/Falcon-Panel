<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { api, explain, kindName } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";
  import { row, shift } from "../lib/motion";
  import CopyServer from "../ui/CopyServer.svelte";
  import Field from "../ui/Field.svelte";
  import Loading from "../ui/Loading.svelte";
  import Password from "../ui/Password.svelte";
  import Popup from "../ui/Popup.svelte";
  import Submit from "../ui/Submit.svelte";
  import Switch from "../ui/Switch.svelte";

  // A place for backups that outlives every machine.
  interface Storage {
    set: boolean;
    endpoint: string;
    region: string;
    bucket: string;
    folder: string;
    key_id: string;
    only: boolean;
  }
  interface Stored {
    server: string;
    id: string;
    name: string;
    at: number;
    size: number;
    build?: { kind: string; version: string };
    spec?: { memory_mb: number };
  }
  let now = $state.raw<Storage | null>(null);
  let form = $state<(Storage & { secret: string }) | null>(null);
  let left = $state.raw<Stored[] | null>(null);
  let looking = $state(false);
  let from = $state.raw<Stored | null>(null);
  let error = $state("");
  let busy = $state(false);

  const load = async () => (now = await api<Storage>("GET", "/storage").catch(() => now));
  onMount(load);

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form) return;
    busy = true;
    error = "";
    try {
      const { set: _, ...body } = form;
      await api("PUT", "/storage", body);
      notify(t("storage.saved"));
      form = null;
      left = null;
      await load();
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }

  async function drop() {
    if ((await ask({ title: t("storage.off_title"), body: t("storage.off_body"), action: t("storage.off"), danger: true })) === null) return;
    await api("DELETE", "/storage").catch((e) => notify(explain(e), true));
    left = null;
    await load();
  }

  async function look() {
    looking = true;
    try {
      left = await api<Stored[]>("GET", "/storage/backups");
    } catch (e) {
      notify(explain(e), true);
    }
    looking = false;
  }

  async function remove(b: Stored) {
    if ((await ask({ title: t("backups.delete_title", { date: when(b.at) }), body: t("backups.delete_body"), action: t("app.delete"), danger: true })) === null) return;
    await api("DELETE", `/storage/backups/${b.server}/${b.id}`).then(
      () => (left = left?.filter((x) => x !== b) ?? null),
      (e) => notify(explain(e), true),
    );
  }
</script>

<section class="stack">
  <div>
    <h2>{t("storage.title")}</h2>
    <p class="soft">{t("storage.lead")}</p>
  </div>
  {#if form}
    <form class="narrow" onsubmit={save}>
      <Field id="s-endpoint" label={t("storage.endpoint")} hint={t("storage.endpoint_hint")}>
        <input id="s-endpoint" bind:value={form.endpoint} required maxlength="300" placeholder="s3.eu-central-1.amazonaws.com" autocomplete="off" autocapitalize="none" spellcheck="false" />
      </Field>
      <Field id="s-bucket" label={t("storage.bucket")}>
        <input id="s-bucket" bind:value={form.bucket} required maxlength="63" autocomplete="off" autocapitalize="none" spellcheck="false" />
      </Field>
      <Field id="s-region" label={t("storage.region")} hint={t("storage.region_hint")}>
        <input id="s-region" bind:value={form.region} maxlength="60" placeholder="auto" autocomplete="off" autocapitalize="none" spellcheck="false" />
      </Field>
      <Field id="s-folder" label={t("storage.folder")} hint={t("storage.folder_hint")}>
        <input id="s-folder" bind:value={form.folder} maxlength="200" autocomplete="off" autocapitalize="none" spellcheck="false" />
      </Field>
      <Field id="s-key" label={t("storage.key")}>
        <input id="s-key" bind:value={form.key_id} required maxlength="200" autocomplete="off" autocapitalize="none" spellcheck="false" />
      </Field>
      <Field id="s-secret" label={t("storage.secret")} hint={now?.set ? t("storage.secret_keep") : ""}>
        <Password id="s-secret" bind:value={form.secret} required={!now?.set} autocomplete="off" />
      </Field>
      <Switch bind:checked={form.only}>{t("storage.only")}<br /><span class="soft small">{t("storage.only_hint")}</span></Switch>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("dbhost.save")}</Submit>
        <button class="button" type="button" onclick={() => (form = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else if now}
    {#if now.set}
      <p><strong>{now.bucket}</strong> <span class="soft">{now.endpoint.replace(/^https?:\/\//, "")}</span><br />{t(now.only ? "storage.now_only" : "storage.now")}</p>
    {/if}
    <div class="row">
      <button class="button" onclick={() => ((form = { ...now!, secret: "" }), (error = ""))}>{t(now.set ? "node.edit" : "storage.add")}</button>
      {#if now.set}
        <button class="button danger" onclick={drop}>{t("storage.off")}</button>
        <Submit type="button" class="" busy={looking} onclick={look}>{t("storage.look")}</Submit>
      {/if}
    </div>
    {#if left?.length === 0}<p role="status">{t("storage.none")}</p>{/if}
    {#if left?.length}
      <ul class="rows">
        {#each left as b (b.server + b.id)}
          <li transition:row animate:flip={shift}>
            <div>
              <strong>{b.name}</strong>
              <p class="small soft num">{when(b.at)}, {bytes(b.size)}{b.build ? `, ${kindName(b.build.kind)} ${b.build.version}` : ""}</p>
            </div>
            <div class="row">
              <button class="button small-button" aria-haspopup="dialog" onclick={() => (from = b)}>{t("copy.from_backup")}</button>
              <button class="button small-button danger" onclick={() => remove(b)}>{t("app.delete")}</button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {:else}
    <Loading />
  {/if}
</section>

{#if from}
  <Popup title={t("copy.from_backup")} onclose={() => (from = null)}><CopyServer from={{ server: from.server, backup: from.id }} name={from.name} kind={from.build?.kind} memory={from.spec?.memory_mb} /></Popup>
{/if}

<style>
  section {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
</style>
