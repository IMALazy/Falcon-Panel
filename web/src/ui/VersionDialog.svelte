<script lang="ts">
  import { api, explain } from "../lib/api";
  import { date, t } from "../lib/i18n.svelte";
  import { notes } from "../lib/notes";
  import Dialog from "./Dialog.svelte";
  import type { Project } from "./Finder.svelte";
  import Loading from "./Loading.svelte";
  import Switch from "./Switch.svelte";
  import type { FileVersion } from "./Versions.svelte";

  // Every version of an installed mod that fits this server, what changed in
  // it, and whether to stay at the installed one.
  let {
    base,
    project,
    installed,
    held,
    idle,
    onhold,
    onpick,
    onclose,
  }: { base: string; project: Project; installed: string; held: boolean; idle: boolean; onhold: (on: boolean) => Promise<void>; onpick: (file: string) => void; onclose: () => void } = $props();

  let list = $state.raw<FileVersion[] | null>(null);
  let error = $state("");
  let chosen = $state("");
  let texts = $state.raw<Record<string, string | null>>({}); // null when it could not be read
  let stay = $state(false);
  $effect(() => void (stay = held));

  // A string, so that the same project again changes nothing.
  const about = $derived(new URLSearchParams({ provider: project.provider, project: project.id }).toString());
  $effect(() => {
    let stale = false;
    api<FileVersion[]>("GET", `${base}/versions?${about}`)
      .then((l) => {
        if (stale) return;
        list = l;
        chosen = (l.find((v) => v.channel === "release") ?? l[0])?.id ?? "";
      })
      .catch((e) => stale || (error = explain(e)));
    return () => (stale = true);
  });

  $effect(() => {
    const file = chosen;
    if (!file || file in texts) return;
    // Moving through the list with the arrows must not ask for every one.
    const timer = setTimeout(async () => {
      const text = await api<{ text: string }>("GET", `${base}/changelog?${about}&${new URLSearchParams({ file })}`).then(
        (r) => r.text,
        () => null,
      );
      texts = { ...texts, [file]: text };
    }, 200);
    return () => clearTimeout(timer);
  });

  const place = $derived(list?.findIndex((v) => v.id === chosen) ?? -1);
  const now = $derived(list?.findIndex((v) => v.id === installed) ?? -1);
  const older = $derived(now >= 0 && place > now);
  const text = $derived(texts[chosen]);

  async function hold(on: boolean) {
    await onhold(on);
    stay = held;
  }
</script>

<Dialog titled="version-title" {onclose}>
  <form
    onsubmit={(e) => {
      e.preventDefault();
      if (chosen && chosen !== installed && idle) onpick(chosen);
    }}
  >
    <h2 id="version-title">{t("version.title", { name: project.title })}</h2>
    {#if error}<p class="error" role="alert">{error}</p>
    {:else if !list}<Loading />
    {:else if !list.length}<p>{t("err.no_fitting_version")}</p>
    {:else}
      <div class="list" role="radiogroup" aria-label={t("addon.version")}>
        {#each list as v (v.id)}
          <label>
            <input type="radio" name="version" value={v.id} bind:group={chosen} />
            <span class="name">{v.channel === "beta" ? t("addon.channel_beta", { name: v.name }) : v.channel === "alpha" ? t("addon.channel_alpha", { name: v.name }) : v.name}</span>
            <span class="small num">{v.id === installed ? t("addon.has") : v.published ? date(Date.parse(v.published)) : ""}</span>
          </label>
        {/each}
      </div>
      <div>
        <h3>{t("version.notes")}</h3>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="notes small" role="region" aria-label={t("version.notes")} tabindex="0">
          {#if text === undefined}<p class="soft">{t("app.loading")}</p>
          {:else if text === null}<p class="soft">{t("version.notes_failed")}</p>
          {:else}
            {#each notes(text) as n, i (i)}<p class={n.kind}>{n.text}</p>{:else}<p class="soft">{t("version.notes_none")}</p>{/each}
          {/if}
        </div>
      </div>
      {#if older}<p class="note small">{t("version.older")}</p>{/if}
      {#if !idle}<p class="small soft">{t("version.stop_first")}</p>{/if}
    {/if}
    <Switch bind:checked={stay} onchange={hold}>{t("version.hold")}<br /><span class="soft small">{t("version.hold_hint")}</span></Switch>
    <div class="row">
      {#if list?.length}<button class="button main" disabled={!idle || !chosen || chosen === installed}>{t("version.use")}</button>{/if}
      <button class="button" type="button" onclick={onclose}>{t("app.close")}</button>
    </div>
  </form>
</Dialog>

<style>
  form {
    grid-template-columns: minmax(0, 1fr);
    gap: 1.1rem;
  }
  h3 {
    font-size: 1rem;
    font-weight: 700;
  }
  .list {
    max-height: 13rem;
    overflow-y: auto;
    border-block: 1px solid var(--line);
  }
  label {
    position: relative; /* holds the hidden button of its row */
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.8rem;
    min-height: 44px;
    padding: 0.3rem 0.8rem;
    cursor: pointer;
  }
  label:hover {
    background: var(--raised);
  }
  /* The whole row is the mark, with the falcon's cut on its free side. */
  label:has(:checked) {
    background: linear-gradient(to bottom right, var(--ink) 50%, transparent calc(50% + 1px)) 100% 0 / 12px 100% no-repeat, linear-gradient(var(--ink), var(--ink)) 0 0 / calc(100% - 11.5px) 100% no-repeat;
    color: var(--on-ink);
    padding-right: 1.6rem;
  }
  label:has(:focus-visible) {
    outline: 3px solid var(--ink);
    outline-offset: -3px;
  }
  label:has(:checked:focus-visible) {
    outline-color: var(--field);
  }
  input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .name {
    min-width: 0;
    font-weight: 650;
    overflow-wrap: anywhere;
  }
  .small.num {
    flex: none;
  }
  .notes {
    max-height: 11rem;
    margin-top: 0.4rem;
    padding: 0.7rem 0.9rem;
    overflow-y: auto;
    background: var(--raised);
    overflow-wrap: anywhere;
  }
  .notes p + p {
    margin-top: 0.3rem;
  }
  .head {
    font-weight: 700;
  }
  .notes .head:not(:first-child) {
    margin-top: 0.8rem;
  }
  .item {
    padding-left: 1rem;
    text-indent: -1rem;
  }
  .item::before {
    content: "";
    display: inline-block;
    width: 0.45rem;
    height: 0.45rem;
    margin: 0 0.55rem 0.1rem 0;
    background: var(--field);
    clip-path: polygon(30% 0, 100% 0, 70% 100%, 0 100%);
  }
</style>
