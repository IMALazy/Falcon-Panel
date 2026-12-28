<script lang="ts">
  import { api, explain, isIdle, kindName, type Server, type Status } from "../lib/api";
  import { notify, session } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import Submit from "../ui/Submit.svelte";
  import CopyServer from "../ui/CopyServer.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import Leave from "../ui/Leave.svelte";
  import Popup from "../ui/Popup.svelte";
  import Empty from "../ui/Empty.svelte";
  import Loading from "../ui/Loading.svelte";

  let { server, status, onchange }: { server: Server; status: Status | null; onchange: (s: Server) => void } = $props();

  interface Backup {
    id: string;
    at: number;
    size: number;
    raw: number; // unpacked
    auto: boolean;
    build?: { kind: string; version: string };
    skipped?: string[]; // locked at the time
    left_out?: string[]; // on purpose
    here: boolean;
    stored: boolean; // in the storage outside
  }

  let list = $state.raw<Backup[] | null>(null);
  let usage = $state.raw<{ files: number; backups: number } | null>(null);
  let error = $state("");
  let copying = $state.raw<Backup | null>(null);

  const base = $derived(`/servers/${server.id}/backups`);
  const making = $derived(!!status?.backup);
  const idle = $derived(!making && isIdle(status));
  const ready = $derived(!making && ["offline", "crashed", "asleep", "running"].includes(status?.state ?? ""));

  async function load() {
    try {
      list = await api<Backup[]>("GET", base);
      error = "";
      usage = await api("GET", `/servers/${server.id}/usage`);
    } catch (e) {
      error = explain(e);
    }
  }
  // Load at first, and again whenever a backup has just ended.
  $effect(() => {
    if (!making) load();
  });

  const run = (job: Promise<unknown>, done = "") =>
    job.then(
      () => done && notify(done),
      (e) => notify(explain(e), true),
    );

  // The state of the server says a moment later that the backup has begun.
  let asked = $state(false);
  $effect(() => {
    if (making) asked = false;
  });
  async function create() {
    asked = true;
    await run(api("POST", base));
    setTimeout(() => (asked = false), 1500);
  }

  async function restore(b: Backup) {
    const facts = [
      { label: t("backups.server"), value: server.name },
      { label: t("backups.made"), value: `${when(b.at)} (${t(b.auto ? "backups.auto" : "backups.manual").toLowerCase()})` },
      ...(b.build ? [{ label: t("backups.build"), value: `${kindName(b.build.kind)} ${b.build.version}` }] : []),
      { label: t("backups.packed"), value: bytes(b.size) },
      { label: t("backups.unpacked"), value: bytes(b.raw) },
      ...(b.skipped?.length ? [{ label: t("backups.left_out"), value: b.skipped.join(", ") }] : []),
      ...(b.left_out?.length ? [{ label: t("skip.kept"), value: b.left_out.join(", ") }] : []),
    ];
    const q = { title: t("backups.restore_title", { date: when(b.at) }), body: t("backups.restore_warning"), facts };
    // A server that was never fully installed has nothing worth saving.
    const answer = await ask(ready ? { ...q, action: t("backups.save_first"), other: { action: t("backups.restore_now"), danger: true } } : { ...q, action: t("backups.restore"), danger: true });
    if (answer !== null) await run(api("POST", `${base}/${b.id}/restore${ready && answer === "" ? "?save=1" : ""}`));
  }

  async function remove(b: Backup) {
    if ((await ask({ title: t("backups.delete_title", { date: when(b.at) }), body: t("backups.delete_body"), action: t("app.delete"), danger: true })) === null) return;
    await run(api("DELETE", `${base}/${b.id}`), t("backups.deleted"));
    await load();
  }
</script>

{#snippet make()}<Submit type="button" busy={asked || making} disabled={!ready} onclick={create}>{t("backups.create")}</Submit>{/snippet}

<div class="stack">
  <div class="top">
    <p class="lead">{t("backups.lead")}</p>
    {#if list?.length}{@render make()}{/if}
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if list?.length === 0}
    <Empty title={t("backups.empty")} about={t("backups.empty_about")}>{@render make()}</Empty>
  {:else if list}
    {#if !idle && !making}<p class="soft">{t("backups.restore_off")}</p>{/if}
    <ul class="rows">
      {#each list as b (b.id)}
        <li transition:row animate:flip={shift}>
          <div>
            <strong>{when(b.at)}</strong>
            <p class="small soft num">{t(b.auto ? "backups.auto" : "backups.manual")}, {bytes(b.size)}{b.build ? `, ${kindName(b.build.kind)} ${b.build.version}` : ""}{b.stored ? `, ${t(b.here ? "backups.both" : "backups.away")}` : ""}</p>
            {#if b.skipped?.length}<p class="small">{t("backups.skipped", { n: b.skipped.length, names: b.skipped.join(", ") })}</p>{/if}
          </div>
          <div class="row">
            <button class="button small-button" disabled={!idle} onclick={() => restore(b)}>{t("backups.restore")}</button>
            {#if session.user?.admin && b.build}<button class="button small-button" aria-haspopup="dialog" onclick={() => (copying = b)}>{t("copy.from_backup")}</button>{/if}
            <a class="button small-button" href="/api{base}/{b.id}" download>{t("files.download")}</a>
            <button class="button small-button danger" onclick={() => remove(b)}>{t("app.delete")}</button>
          </div>
        </li>
      {/each}
    </ul>
  {:else if !error}
    <Loading />
  {/if}
  {#if server.perms.includes("settings")}
    <Disclosure title={t("skip.title", { n: server.backup_skip.length })}><Leave {server} {onchange} /></Disclosure>
  {/if}
  {#if usage}<p class="small soft num">{t("backups.usage", { files: bytes(usage.files), backups: bytes(usage.backups) })}</p>{/if}
</div>

{#if copying}
  <Popup title={t("copy.from_backup")} onclose={() => (copying = null)}><CopyServer from={{ server: server.id, backup: copying.id }} name={server.name} kind={server.kind} memory={server.memory_mb} node={server.node} /></Popup>
{/if}

<style>
  .lead {
    max-width: 42rem;
  }
</style>
