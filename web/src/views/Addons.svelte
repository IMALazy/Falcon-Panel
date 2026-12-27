<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import { api, explain, kindName, type Server, type Status } from "../lib/api";
  import { go, notify, route } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t } from "../lib/i18n.svelte";
  import Check from "../ui/Check.svelte";
  import Cover from "../ui/Cover.svelte";
  import Empty from "../ui/Empty.svelte";
  import Finder, { type Project } from "../ui/Finder.svelte";
  import Loading from "../ui/Loading.svelte";
  import { power } from "../ui/power";
  import Search from "../ui/Search.svelte";
  import Segments from "../ui/Segments.svelte";
  import UpdatePlan, { type Plan } from "../ui/UpdatePlan.svelte";
  import VersionDialog from "../ui/VersionDialog.svelte";
  import Versions from "../ui/Versions.svelte";
  import ModPage from "./ModPage.svelte";

  let { server, status, canStop }: { server: Server; status: Status | null; canStop: boolean } = $props();

  interface Row {
    name: string;
    enabled: boolean;
    size: number;
    version?: string;
    project?: Project;
    file?: string; // the installed version
    held?: boolean;
    // What a file neither site knows says about itself.
    title?: string;
    icon?: boolean;
  }

  const base = $derived(`/servers/${server.id}/addons`);
  const plugins = $derived(["paper", "purpur"].includes(status?.kind ?? server.kind));
  const idle = $derived(["offline", "crashed", "asleep"].includes(status?.state ?? "") && !status?.task && !status?.backup);

  let finding = $state(false);
  let rows = $state.raw<Row[] | null>(null);
  let updates = $state.raw<Record<string, string> | null>(null);
  let error = $state("");
  let busy = $state(""); // what is being worked on
  let other = $state(""); // the search result whose versions are open
  let file = $state("");
  let query = $state("");
  let picked = $state<string[]>([]);
  let choosing = $state(""); // the installed file whose versions are open
  let plan = $state.raw<Plan | null>(null);

  // The page of one mod has its own address. The list stays behind it, so that
  // going back finds the search and the place in it as they were.
  const home = $derived(`/server/${server.id}/addons`);
  const shownMod = $derived.by(() => {
    const [provider, ...id] = (new URLSearchParams(route.path.split("?")[1] ?? "").get("mod") ?? "").split(":");
    return id.length ? { provider, id: id.join(":") } : null;
  });
  const modLink = (p: Project) => `#${home}?${new URLSearchParams({ mod: `${p.provider}:${p.id}` })}`;
  let place = 0;
  let came = false;
  $effect.pre(() => {
    if (shownMod) {
      place = untrack(() => scrollY);
      tick().then(() => scrollTo(0, 0));
    } else if (came) tick().then(() => scrollTo(0, place));
    came = true;
  });
  // Going back in the browser and with the button are the same thing, unless
  // the page was opened from outside.
  let inside = false;
  const leave = () => (inside ? history.back() : go(home));
  const enter = (e: MouseEvent) => (inside ||= !!(e.target as Element).closest('a[href*="?mod="]'));

  const title = (r: Row) => r.project?.title ?? r.title ?? r.name;

  async function load() {
    try {
      rows = (await api<Row[]>("GET", base)).sort((a, b) => title(a).localeCompare(title(b)));
      picked = picked.filter((n) => rows!.some((r) => r.name === n));
      error = "";
      updates = rows.length ? await api<Record<string, string>>("GET", `${base}/updates`).catch(() => null) : {};
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(load);

  // A short list is read faster than it is searched.
  const LONG = 8;
  const shown = $derived((rows ?? []).filter((r) => `${title(r)}\n${r.name}`.toLowerCase().includes(query.trim().toLowerCase())));
  const every = $derived(shown.length > 0 && shown.every((r) => picked.includes(r.name)));
  const waiting = (r: Row) => (r.held ? undefined : updates?.[r.name]);
  const pending = $derived((rows ?? []).filter(waiting).length);
  const open = $derived(rows?.find((r) => r.name === choosing));
  // The same mod may have come from the other site, which only its name tells.
  const same = (p: Project) => rows?.find((r) => r.project?.provider === p.provider && r.project.id === p.id);
  const has = (p: Project) => !!same(p) || (rows?.some((r) => r.project?.title.toLowerCase() === p.title.toLowerCase()) ?? false);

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

  const change = (names: string[], op: string) =>
    work(names[0], async () => {
      await api("POST", `${base}/change`, { op, names });
      return t("files.done");
    });

  // Only what is not yet as wanted, or the server would refuse.
  const turn = (on: boolean) => change(picked.filter((n) => rows?.find((r) => r.name === n)?.enabled !== on), on ? "enable" : "disable");

  async function hold(r: Row, held: boolean) {
    try {
      await api("PUT", `${base}/hold`, { provider: r.project?.provider, project: r.project?.id, held });
      rows = (rows ?? []).map((x) => (x.name === r.name ? { ...x, held } : x));
    } catch (e) {
      notify(explain(e), true);
    }
  }

  function pickVersion(r: Row, version: string) {
    choosing = "";
    if (r.project) install(r.project, version);
  }

  async function stop() {
    const n = status?.players?.online ?? 0;
    if (n && (await ask({ title: t("addon.stop_title", { n }), body: t("addon.stop_body"), action: t("power.stop"), danger: true })) === null) return;
    await power(server.id, "stop");
  }

  async function removePicked() {
    const l = rows?.filter((r) => picked.includes(r.name)) ?? [];
    if (l.length === 1) return remove(l[0]);
    if ((await ask({ title: t("addon.delete_many", { n: l.length }), body: t("addon.delete_body"), links: l.map((r) => ({ label: title(r), href: "" })), action: t("app.delete"), danger: true })) !== null)
      await change(l.map((r) => r.name), "delete");
  }

  async function remove(r: Row) {
    if ((await ask({ title: t("addon.delete_title", { name: title(r) }), body: t("addon.delete_body"), action: t("app.delete"), danger: true })) !== null) await change([r.name], "delete");
  }
</script>

{#if shownMod}
  {#key shownMod.provider + shownMod.id}
    <ModPage {base} provider={shownMod.provider} id={shownMod.id} runs={`${kindName(status?.kind ?? server.kind)} ${status?.version ?? server.version}`} {same} {has} ready={rows !== null} {idle} {busy} onback={leave} oninstall={install} />
  {/key}
{/if}
<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="stack" hidden={!!shownMod} onclickcapture={enter}>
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
    <Finder path="{base}/search" groups="{base}/categories" {has} open={modLink} label={t(plugins ? "addon.search_plugins" : "addon.search_mods")}>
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
      {#if status?.state === "running" || status?.state === "starting"}
        <div class="row">
          <p class="soft">{t("addon.running")}</p>
          {#if canStop}<button class="button small-button" onclick={stop}>{t("addon.stop")}</button>{/if}
        </div>
      {:else if updates && !pending}<p class="soft">{t("addon.current")}</p>{/if}
      {#if rows.length > 1 && (idle || rows.length > LONG)}
        <div class="tools">
          {#if idle}<Check checked={every} some={!every && picked.length > 0} onchange={(on) => (picked = on ? [...new Set([...picked, ...shown.map((r) => r.name)])] : picked.filter((n) => !shown.some((r) => r.name === n)))}>{picked.length ? t("files.selected", { n: picked.length }) : t("addon.pick_all")}</Check>{/if}
          {#if idle && picked.length}
            <div class="row">
              <button class="button small-button" disabled={!!busy || !rows.some((r) => picked.includes(r.name) && !r.enabled)} onclick={() => turn(true)}>{t("addon.enable")}</button>
              <button class="button small-button" disabled={!!busy || !rows.some((r) => picked.includes(r.name) && r.enabled)} onclick={() => turn(false)}>{t("addon.disable")}</button>
              <button class="button small-button danger" disabled={!!busy} onclick={removePicked}>{t("app.delete")}</button>
            </div>
          {/if}
          {#if rows.length > LONG}<div class="seek"><Search label={t("addon.filter")} bind:value={query} /></div>{/if}
        </div>
        {#if !shown.length}<p class="soft">{t("addon.no_match")}</p>{/if}
      {/if}
      <ul class="rows">
        {#each shown as r (r.name)}
          <li transition:row animate:flip={shift}>
            <div class="what">
              {#if idle && rows.length > 1}
                <div class="pick"><Check label={t("addon.pick", { name: title(r) })} checked={picked.includes(r.name)} onchange={(on) => (picked = on ? [...picked, r.name] : picked.filter((n) => n !== r.name))} /></div>
              {/if}
              <Cover src={r.project?.icon ?? (r.icon ? `/api${base}/icon?${new URLSearchParams({ name: r.name, size: String(r.size) })}` : undefined)} name={title(r)} off={!r.enabled} />
              <div>
                {#if r.project}<a href={modLink(r.project)}><strong>{r.project.title}</strong></a>{:else}<strong>{title(r)}</strong>{/if}
                {#if !r.enabled}<span class="small">({t("addon.off")})</span>{/if}
                <p class="small num">{waiting(r) ? t("addon.to", { old: r.version ?? "", new: waiting(r) ?? "" }) : (r.version ?? t("addon.unknown"))}{#if r.held}, {t("addon.held")}{/if}</p>
                <p class="small soft num">{title(r) !== r.name ? `${r.name}, ` : ""}{bytes(r.size)}{#if !r.project && r.version}, {t("addon.unlisted")}{/if}</p>
              </div>
            </div>
            <div class="row">
              {#if waiting(r)}<button class="button small-button main" disabled={!idle || !!busy} onclick={() => update([r.name], false)}>{t("addon.update")}</button>{/if}
              {#if r.project}<button class="button small-button" aria-haspopup="dialog" aria-label={t("version.title", { name: title(r) })} disabled={!!busy} onclick={() => (choosing = r.name)}>{t("addon.version")}</button>{/if}
              <button class="button small-button" disabled={!idle || !!busy} onclick={() => change([r.name], r.enabled ? "disable" : "enable")}>{t(r.enabled ? "addon.disable" : "addon.enable")}</button>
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
{#if open?.project}<VersionDialog {base} project={open.project} installed={open.file ?? ""} held={!!open.held} idle={idle && !busy} onhold={(on) => hold(open, on)} onpick={(v) => pickVersion(open, v)} onclose={() => (choosing = "")} />{/if}
{#if plan}<UpdatePlan {plan} onyes={agree} onclose={() => (plan = null)} />{/if}

<style>
  .stack {
    gap: 1.1rem;
  }
  .stack[hidden] {
    display: none;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem 1.2rem;
    min-height: 44px;
  }
  .seek {
    flex: 0 1 18rem;
    margin-left: auto;
  }
  @media (max-width: 600px) {
    .seek {
      flex-basis: 100%;
    }
  }
  .pick {
    flex: none;
    align-self: center;
  }
  .what {
    display: flex;
    flex: 1 1 18rem;
    gap: 0.9rem;
  }
  .what > div {
    min-width: 0;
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
