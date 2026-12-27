<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { notes } from "../lib/notes";

  // What changed in a version. text is undefined while it loads, and null when
  // it could not be read.
  let { text }: { text: string | null | undefined } = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="notes small" role="region" aria-label={t("version.notes")} tabindex="0">
  {#if text === undefined}<p class="soft">{t("app.loading")}</p>
  {:else if text === null}<p class="soft">{t("version.notes_failed")}</p>
  {:else}
    {#each notes(text) as n, i (i)}<p class={n.kind}>{n.text}</p>{:else}<p class="soft">{t("version.notes_none")}</p>{/each}
  {/if}
</div>

<style>
  .notes {
    max-height: 11rem;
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
