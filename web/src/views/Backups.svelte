<script lang="ts">
  import { api, explain, kindName, type Server, type Status } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";

  let { server, status }: { server: Server; status: Status | null } = $props();

  interface Backup {
    id: string;
    at: number;
    size: number;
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

  async function restore(b: Backup) {
    if ((await ask({ title: t("backups.restore_title", { date: when(b.at) }), body: t("backups.restore_body"), action: t("backups.restore"), danger: true })) !== null) await run(api("POST", `${base}/${b.id}/restore`));
  }

  async function remove(b: Backup) {
    if ((await ask({ title: t("backups.delete_title", { date: when(b.at) }), body: t("backups.delete_body"), action: t("app.delete"), danger: true })) === null) return;
    await run(api("DELETE", `${base}/${b.id}`), t("backups.deleted"));
    await load();
  }
</script>

<div class="stack">
  <div class="top">
    <p class="lead">{t("backups.lead")}</p>
    <button class="button main" disabled={!ready} onclick={() => run(api("POST", base))}>{t("backups.create")}</button>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if list?.length === 0}
    <p class="soft">{t("backups.empty")}</p>
  {:else if list}
    {#if !idle && !making}<p class="soft">{t("backups.restore_off")}</p>{/if}
    <ul class="rows">
      {#each list as b (b.id)}
        <li>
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
  {/if}
  {#if usage}<p class="small soft num">{t("backups.usage", { files: bytes(usage.files), backups: bytes(usage.backups) })}</p>{/if}
</div>

<style>
  .lead {
    max-width: 42rem;
  }
</style>
