<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import { api, explain, kindName, type Server, type Status } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t } from "../lib/i18n.svelte";
  import Empty from "../ui/Empty.svelte";
  import Finder, { type Project } from "../ui/Finder.svelte";
  import Loading from "../ui/Loading.svelte";
  import Segments from "../ui/Segments.svelte";
  import UpdatePlan, { type Plan } from "../ui/UpdatePlan.svelte";
  import Versions from "../ui/Versions.svelte";

  let { server, status }: { server: Server; status: Status | null } = $props();

  interface Row {
    name: string;
    enabled: boolean;
    size: number;
    version?: string;
    project?: Project;
  }

  const base = $derived(`/servers/${server.id}/addons`);
  const plugins = $derived(["paper", "purpur"].includes(status?.kind ?? server.kind));
  const idle = $derived(["offline", "crashed"].includes(status?.state ?? "") && !status?.task && !status?.backup);

  let finding = $state(false);
  let rows = $state.raw<Row[] | null>(null);
  let updates = $state.raw<Record<string, string> | null>(null);
  let error = $state("");
  let busy = $state(""); // what is being worked on
  let other = $state(""); // the search result whose versions are open
  let file = $state("");
  let plan = $state.raw<Plan | null>(null);

  async function load() {
    try {
      rows = (await api<Row[]>("GET", base)).sort((a, b) => (a.project?.title ?? a.name).localeCompare(b.project?.title ?? b.name));
      error = "";
      updates = rows.length ? await api<Record<string, string>>("GET", `${base}/updates`).catch(() => null) : {};
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(load);

  const pending = $derived(Object.keys(updates ?? {}).length);
  const has = (p: Project) => rows?.some((r) => (r.project?.provider === p.provider && r.project.id === p.id) || r.project?.title.toLowerCase() === p.title.toLowerCase()) ?? false;

  async function work(name: string, job: () => Promise<string>) {
    busy = name;
    try {
      notify(await job());
    } catch (e) {
      notify(explain(e), true);
    }
    busy = "";
    await load();
  }

  const install = (p: Project, version = "") =>
    work(p.id, async () => {
      const r = await api<{ installed: string[] }>("POST", `${base}/install`, { provider: p.provider, project: p.id, file: version });
      other = "";
      return t(status?.state === "running" ? "addon.done_restart" : "addon.done", { names: r.installed.join(", ") });
    });

  const update = (names: string[], backup: boolean, token = "") =>
    work(names[0] ?? "*", async () => {
      const r = await api<{ updated: string[]; added: string[] }>("POST", `${base}/update`, { names, backup, plan: token });
      return r.added.length ? t("addon.updated_added", { n: r.updated.length, names: r.added.join(", ") }) : t("addon.updated", { n: r.updated.length });
    });

  async function updateAll() {
    busy = "?";
    try {
      plan = await api<Plan>("GET", `${base}/plan`);
    } catch (e) {
      notify(explain(e), true);
    }
    busy = "";
  }

  // The panel refuses if the plan is no longer what was shown here.
  async function agree() {
    const token = plan?.token;
    plan = null;
    if (token) await update([], true, token);
  }

  const change = (r: Row, op: string) =>
    work(r.name, async () => {
      await api("POST", `${base}/change`, { op, names: [r.name] });
      return t("files.done");
    });

  async function remove(r: Row) {
    if ((await ask({ title: t("addon.delete_title", { name: r.project?.title ?? r.name }), body: t("addon.delete_body"), action: t("app.delete"), danger: true })) !== null) await change(r, "delete");
  }
</script>

<div class="stack">
  <div class="top">
    <Segments
      label={t(plugins ? "tab.plugins" : "tab.mods")}
      bind:value={finding}
      options={[
        { value: false, label: t("addon.installed") + (rows?.length ? ` (${rows.length})` : "") },
        { value: true, label: t("addon.find") },
      ]}
    />
    {#if !finding && pending}<button class="button" disabled={!idle || !!busy} onclick={updateAll}>{busy === "?" ? t("addon.checking") : t("addon.update_all", { n: pending })}</button>{/if}
  </div>

  {#if finding}
    <p class="soft">{t("addon.fits", { kind: kindName(status?.kind ?? server.kind), version: status?.version ?? server.version })}</p>
    <Finder path="{base}/search" label={t(plugins ? "addon.search_plugins" : "addon.search_mods")}>
      {#snippet actions(p)}
        <div class="act">
          {#if has(p)}<strong class="small">{t("addon.has")}</strong>{/if}
          {#if other === p.id}
            <Versions path={`${base}/versions?${new URLSearchParams({ provider: p.provider, project: p.id })}`} bind:value={file} />
            <button class="button small-button" disabled={!!busy || !file} onclick={() => install(p, file)}>{t(busy === p.id ? "addon.installing" : "addon.install")}</button>
          {:else}
            {#if !has(p)}<button class="button small-button" aria-label="{t('addon.install')} {p.title}" disabled={!!busy} onclick={() => install(p)}>{t(busy === p.id ? "addon.installing" : "addon.install")}</button>{/if}
            <button class="link small" onclick={() => ((other = p.id), (file = ""))}>{t("addon.other")}</button>
          {/if}
        </div>
      {/snippet}
    </Finder>
  {:else}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if rows?.length === 0}
      <Empty title={t("addon.none")} about={t("addon.none_about")}><button class="button main" onclick={() => (finding = true)}>{t("addon.find")}</button></Empty>
    {:else if rows}
      {#if status?.state === "running" || status?.state === "starting"}<p class="soft">{t("addon.running")}</p>{:else if updates && !pending}<p class="soft">{t("addon.current")}</p>{/if}
      <ul class="rows">
        {#each rows as r (r.name)}
          <li class={{ off: !r.enabled }} transition:row animate:flip={shift}>
            <div class="what">
              {#if r.project?.icon}<img src={r.project.icon} alt="" width="44" height="44" loading="lazy" />{:else}<span class="blank"></span>{/if}
              <div>
                {#if r.project}<a href={r.project.page} target="_blank" rel="noreferrer"><strong>{r.project.title}</strong></a>{:else}<strong>{r.name}</strong>{/if}
                {#if !r.enabled}<span class="small">({t("addon.off")})</span>{/if}
                <p class="small num">{updates?.[r.name] ? t("addon.to", { old: r.version ?? "", new: updates[r.name] }) : (r.version ?? t("addon.unknown"))}</p>
                <p class="small soft num">{r.project ? `${r.name}, ` : ""}{bytes(r.size)}</p>
              </div>
            </div>
            <div class="row">
              {#if updates?.[r.name]}<button class="button small-button main" disabled={!idle || !!busy} onclick={() => update([r.name], false)}>{t("addon.update")}</button>{/if}
              <button class="button small-button" disabled={!idle || !!busy} onclick={() => change(r, r.enabled ? "disable" : "enable")}>{t(r.enabled ? "addon.disable" : "addon.enable")}</button>
              <button class="button small-button danger" disabled={!idle || !!busy} onclick={() => remove(r)}>{t("app.delete")}</button>
            </div>
          </li>
        {/each}
      </ul>
    {:else if !error}
      <Loading />
    {/if}
  {/if}
</div>
{#if plan}<UpdatePlan {plan} onyes={agree} onclose={() => (plan = null)} />{/if}

<style>
  .stack {
    gap: 1.1rem;
  }
  .what {
    display: flex;
    flex: 1 1 18rem;
    gap: 0.9rem;
  }
  .what > div {
    min-width: 0;
  }
  img,
  .blank {
    flex: none;
    width: 44px;
    height: 44px;
    border-radius: 6px;
    background: var(--raised);
    object-fit: cover;
  }
  .off img {
    filter: grayscale(1);
    opacity: 0.6;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem 0.9rem;
    max-width: 100%;
  }
  .act :global(.select) {
    width: 16rem;
    max-width: 100%;
  }
</style>
