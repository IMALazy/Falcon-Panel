<script lang="ts">
  import { api, explain, kindName, type Server, type Status } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";
  import { flip } from "svelte/animate";
  import { reveal, row, shift } from "../lib/motion";
  import Submit from "../ui/Submit.svelte";
  import Empty from "../ui/Empty.svelte";
  import Skeleton from "../ui/Skeleton.svelte";

  let { server, status }: { server: Server; status: Status | null } = $props();

  interface Backup {
    id: string;
    at: number;
    size: number;
    raw: number; // unpacked
    auto: boolean;
    build?: { kind: string; version: string };
    skipped?: string[];
  }

  let list = $state.raw<Backup[] | null>(null);
  let usage = $state.raw<{ files: number; backups: number } | null>(null);
  let error = $state("");

  const base = $derived(`/servers/${server.id}/backups`);
  const making = $derived(!!status?.backup);
  const idle = $derived(!making && ["offline", "crashed", "install_failed"].includes(status?.state ?? ""));
  const ready = $derived(!making && ["offline", "crashed", "running"].includes(status?.state ?? ""));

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
    <ul class="rows" in:reveal>
      {#each list as b (b.id)}
        <li transition:row animate:flip={shift}>
          <div>
            <strong>{when(b.at)}</strong>
            <p class="small soft num">{t(b.auto ? "backups.auto" : "backups.manual")}, {bytes(b.size)}{b.build ? `, ${kindName(b.build.kind)} ${b.build.version}` : ""}</p>
            {#if b.skipped?.length}<p class="small">{t("backups.skipped", { n: b.skipped.length, names: b.skipped.join(", ") })}</p>{/if}
          </div>
          <div class="row">
            <button class="button small-button" disabled={!idle} onclick={() => restore(b)}>{t("backups.restore")}</button>
            <a class="button small-button" href="/api{base}/{b.id}" download>{t("files.download")}</a>
            <button class="button small-button danger" onclick={() => remove(b)}>{t("app.delete")}</button>
          </div>
        </li>
      {/each}
    </ul>
  {:else if !error}
    <Skeleton rows={4} />
  {/if}
  {#if usage}<p class="small soft num">{t("backups.usage", { files: bytes(usage.files), backups: bytes(usage.backups) })}</p>{/if}
</div>

<style>
  .lead {
    max-width: 42rem;
  }
</style>
