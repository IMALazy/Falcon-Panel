<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import Finder, { type Project } from "./Finder.svelte";
  import Versions from "./Versions.svelte";

  let { project = $bindable(null), file = $bindable("") }: { project: Project | null; file: string } = $props();
</script>

{#if project}
  <div class="chosen">
    {#if project.icon}<img src={project.icon} alt="" width="56" height="56" />{/if}
    <div>
      <p class="small soft">{t("pack.chosen")}</p>
      <strong>{project.title}</strong>
    </div>
    <button type="button" class="link" onclick={() => ((project = null), (file = ""))}>{t("pack.change")}</button>
  </div>
  <div class="field">
    <span class="label">{t("addon.version")}</span>
    <Versions path={`/packs/versions?${new URLSearchParams({ provider: project.provider, project: project.id })}`} bind:value={file} showGame />
  </div>
{:else}
  <Finder path="/packs" groups="/packs/categories" label={t("addon.search_packs")}>
    {#snippet actions(p)}
      <button type="button" class="button small-button" onclick={() => (project = p)}>{t("pack.choose")}</button>
    {/snippet}
  </Finder>
{/if}

<style>
  .chosen {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 1rem;
    padding: 1rem;
    padding-left: 3.4rem;
    background: linear-gradient(105deg, var(--ink) 1.7rem, var(--raised) calc(1.7rem + 1px));
  }
  .chosen > div {
    flex: 1;
  }
  img {
    border-radius: 6px;
  }
</style>
