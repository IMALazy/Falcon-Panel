<script lang="ts" module>
  import type { Project } from "../ui/Finder.svelte";
  import type { Shot } from "../ui/Gallery.svelte";

  interface Detail extends Project {
    body: string;
    html: boolean;
    gallery: Shot[];
    links: { kind: string; url: string }[];
    categories: string[];
    license?: string;
    followers?: number;
    created?: string;
  }
</script>

<script lang="ts">
  import { api, explain } from "../lib/api";
  import { date, lang, t, type Key } from "../lib/i18n.svelte";
  import Cover from "../ui/Cover.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import { readable } from "../ui/Finder.svelte";
  import Gallery from "../ui/Gallery.svelte";
  import Icon from "../ui/Icon.svelte";
  import Loading from "../ui/Loading.svelte";
  import Notes from "../ui/Notes.svelte";
  import Rich from "../ui/Rich.svelte";
  import Segments from "../ui/Segments.svelte";
  import type { FileVersion } from "../ui/Versions.svelte";

  // One mod or plugin as its site shows it, with what this server can do with
  // it. same finds it among what is installed, and has also knows it when it
  // came from the other site. ready says whether it is known yet what is installed.
  let {
    base,
    provider,
    id,
    runs,
    same,
    has,
    ready,
    idle,
    busy,
    onback,
    oninstall,
  }: { base: string; provider: string; id: string; runs: string; same: (p: Project) => { version?: string; file?: string } | undefined; has: (p: Project) => boolean; ready: boolean; idle: boolean; busy: string; onback: () => void; oninstall: (p: Project, version?: string) => void } = $props();

  type Part = "about" | "gallery" | "versions";
  const FEW = 8;
  const about = $derived(new URLSearchParams({ provider, project: id }).toString());

  let mod = $state.raw<Detail | null>(null);
  let error = $state("");
  let part = $state<Part>("about");
  let versions = $state.raw<FileVersion[] | null>(null);
  let versionsError = $state("");
  let all = $state(false);

  $effect(() => {
    let stale = false;
    api<Detail>("GET", `${base}/project?${about}`).then(
      (d) => stale || (mod = d),
      (e) => stale || (error = explain(e)),
    );
    api<FileVersion[]>("GET", `${base}/versions?${about}`).then(
      (l) => stale || (versions = l),
      (e) => stale || (versionsError = explain(e)),
    );
    return () => (stale = true);
  });

  const installed = $derived(mod ? same(mod) : undefined);
  const elsewhere = $derived(!installed && !!mod && has(mod));
  const changes = (file: string) => api<{ text: string }>("GET", `${base}/changelog?${about}&${new URLSearchParams({ file })}`).then((r) => r.text);
  const compact = (n: number) => new Intl.NumberFormat(lang.value, { notation: "compact", maximumFractionDigits: 1 }).format(n);
  const day = (s: string) => date(Date.parse(s));
  const name = (v: FileVersion) => (v.channel === "beta" ? t("addon.channel_beta", { name: v.name }) : v.channel === "alpha" ? t("addon.channel_alpha", { name: v.name }) : v.name);
  const site = $derived(provider === "curseforge" ? "CurseForge" : "Modrinth");
</script>

<div class="stack">
  <button type="button" class="back" onclick={onback}><Icon name="left" size={18} />{t("mod.back")}</button>
  {#if error}
    <p class="error" role="alert">{error}</p>
  {:else if !mod}
    <Loading />
  {:else}
    {const m = $derived(mod)}
    <header>
      <Cover src={m.icon} name={m.title} size={88} />
      <div class="name">
        <h2>{m.title}</h2>
        {#if m.author}<p class="small soft">{t("addon.by", { author: m.author })}</p>{/if}
        <p>{m.summary}</p>
      </div>
      <div class="do">
        {#if installed}
          <strong>{t("mod.installed", { version: installed.version ?? "" })}</strong>
        {:else if elsewhere}
          <strong>{t("addon.has")}</strong>
        {:else if versions?.length === 0}
          <p class="small">{t("mod.none_fits", { runs })}</p>
        {:else}
          <button class="button main" disabled={!ready || !!busy} onclick={() => oninstall(m)}>{t(busy === m.id ? "addon.installing" : "addon.install")}</button>
        {/if}
      </div>
    </header>

    <Segments
      label={t("mod.sections")}
      bind:value={part}
      options={[{ value: "about" as Part, label: t("mod.about") }, ...(m.gallery.length ? [{ value: "gallery" as Part, label: t("mod.gallery", { n: m.gallery.length }) }] : []), { value: "versions" as Part, label: t("mod.versions") }]}
    />

    <div class="split">
      <div class="main-part">
        {#if part === "about"}
          {#if m.body.trim()}<Rich body={m.body} html={m.html} page={m.page} />{:else}<p class="soft">{t("mod.no_about")}</p>{/if}
        {:else if part === "gallery"}
          <Gallery shots={m.gallery} page={m.page} />
        {:else if versionsError}
          <p class="error" role="alert">{versionsError}</p>
        {:else if !versions}
          <Loading />
        {:else if !versions.length}
          <p>{t("mod.none_fits", { runs })}</p>
        {:else}
          <p class="soft">{t("mod.fits", { runs })}</p>
          {#if installed && !idle}<p class="small">{t("version.stop_first")}</p>{/if}
          <ul class="rows versions">
            {#each all ? versions : versions.slice(0, FEW) as v (v.id)}
              <li>
                <div class="version">
                  <strong>{name(v)}</strong>
                  <p class="small soft num">{v.published ? day(v.published) : ""}</p>
                  <Disclosure title={t("version.notes")}>
                    {#await changes(v.id)}<Notes text={undefined} />{:then text}<Notes {text} />{:catch}<Notes text={null} />{/await}
                  </Disclosure>
                </div>
                {#if installed?.file === v.id}
                  <strong class="small">{t("addon.has")}</strong>
                {:else if !elsewhere}
                  <button class="button small-button" aria-label={t(installed ? "mod.use_label" : "mod.install_label", { version: v.name })} disabled={!ready || !!busy || (!!installed && !idle)} onclick={() => oninstall(m, v.id)}>{t(installed ? "mod.use" : "addon.install")}</button>
                {/if}
              </li>
            {/each}
          </ul>
          {#if !all && versions.length > FEW}<button type="button" class="button more" onclick={() => (all = true)}>{t("mod.more", { n: versions.length })}</button>{/if}
        {/if}
      </div>

      <aside>
        <dl>
          <div><dt>{t("mod.downloads")}</dt><dd class="num">{compact(m.downloads)}</dd></div>
          {#if m.followers}<div><dt>{t(provider === "curseforge" ? "mod.likes" : "mod.followers")}</dt><dd class="num">{compact(m.followers)}</dd></div>{/if}
          {#if m.updated}<div><dt>{t("mod.updated")}</dt><dd class="num">{day(m.updated)}</dd></div>{/if}
          {#if m.created}<div><dt>{t("mod.created")}</dt><dd class="num">{day(m.created)}</dd></div>{/if}
          {#if m.license}<div><dt>{t("mod.license")}</dt><dd>{m.license}</dd></div>{/if}
          {#if m.categories.length}<div><dt>{t("mod.categories")}</dt><dd>{m.categories.map(readable).join(", ")}</dd></div>{/if}
        </dl>
        <nav aria-label={t("mod.links")}>
          <a href={m.page} target="_blank" rel="noreferrer">{t("mod.page", { site })}</a>
          {#each m.links as l (l.kind)}<a href={l.url} target="_blank" rel="noreferrer">{t(("mod.link_" + l.kind) as Key)}</a>{/each}
        </nav>
      </aside>
    </div>
  {/if}
</div>

<style>
  .stack {
    grid-template-columns: minmax(0, 1fr);
    gap: 1.4rem;
  }
  .back {
    display: inline-flex;
    align-items: center;
    justify-self: start;
    gap: 0.4rem;
    min-height: 44px;
    margin: -0.4rem 0 -0.6rem -0.2rem;
    padding: 0 0.4rem 0 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 650;
    cursor: pointer;
  }
  .back:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  /* One surface with the falcon's cut, as wide as the page. */
  header {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 1rem 1.4rem;
    padding: 1.4rem 3.6rem 1.4rem 1.4rem;
    border-radius: 6px 0 0 6px;
    background:
      linear-gradient(to bottom right, var(--raised) 50%, transparent calc(50% + 1px)) 100% 0 / 34px 100% no-repeat,
      linear-gradient(var(--raised), var(--raised)) 0 0 / calc(100% - 33.5px) 100% no-repeat;
  }
  .name {
    display: grid;
    gap: 0.25rem;
    overflow-wrap: anywhere;
  }
  h2 {
    font-size: 1.6rem;
    font-weight: 800;
    letter-spacing: -0.01em;
  }
  .name p:last-child {
    margin-top: 0.3rem;
    max-width: 44rem;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 16rem;
    gap: 2.5rem;
    align-items: start;
  }
  .main-part {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
  }
  /* Buttons stay put while what changed unfolds. */
  .versions > li {
    align-items: flex-start;
  }
  .version {
    flex: 1 1 14rem;
  }
  .more {
    justify-self: start;
  }
  aside {
    display: grid;
    gap: 1.25rem;
  }
  dl {
    display: grid;
    gap: 0.9rem;
    margin: 0;
  }
  dt {
    color: var(--soft);
    font-size: 0.875rem;
  }
  dd {
    margin: 0;
    font-weight: 650;
    overflow-wrap: anywhere;
  }
  nav {
    display: grid;
    justify-items: start;
    padding-top: 0.6rem;
    border-top: 1px solid var(--line);
  }
  nav a {
    display: flex;
    align-items: center;
    min-height: 40px;
  }
  @media (pointer: coarse), (max-width: 820px) {
    nav a {
      min-height: 44px;
    }
  }
  @media (min-width: 901px) {
    aside {
      position: sticky;
      top: 1.5rem;
    }
  }
  @media (max-width: 900px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
    }
    aside {
      padding-top: 1.4rem;
      border-top: 1px solid var(--line);
    }
    dl {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 600px) {
    header {
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      gap: 1rem;
      padding: 1.1rem 2.2rem 1.1rem 1.1rem;

      background:
        linear-gradient(to bottom right, var(--raised) 50%, transparent calc(50% + 1px)) 100% 0 / 22px 100% no-repeat,
        linear-gradient(var(--raised), var(--raised)) 0 0 / calc(100% - 21.5px) 100% no-repeat;
    }
    header > :global(:first-child) {
      --size: 60px !important;
    }
    h2 {
      font-size: 1.3rem;
    }
    .do {
      grid-column: 1 / -1;
    }
    .do .button {
      width: 100%;
    }
  }
</style>
