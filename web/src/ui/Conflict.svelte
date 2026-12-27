<script lang="ts">
  import { diff } from "../lib/diff";
  import { t } from "../lib/i18n.svelte";
  import Dialog from "./Dialog.svelte";

  // Shows how the person's text differs from the one on the server.
  let { name, theirs, mine, again, busy, onsave, onload, onclose }: { name: string; theirs: string; mine: string; again: boolean; busy: boolean; onsave: () => void; onload: () => void; onclose: () => void } = $props();

  const MOST = 2000;
  const rows = $derived(diff(theirs, mine));
</script>

<Dialog titled="conflict-title" wide {onclose}>
  <div class="stack">
    <h2 id="conflict-title">{t("files.changed_title")}</h2>
    <p role="status">{t(again ? "files.changed_again" : "files.review_body")}</p>
    <p class="small"><span class="mono">{name}</span><br />{t("files.theirs")}<br />{t("files.mine")}</p>
    {#if rows.length}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="diff mono" role="region" aria-label={t("files.diff")} tabindex="0">
        {#each rows.slice(0, MOST) as r, i (i)}
          {#if r.kind === "~"}
            <p class="gap">⋯</p>
          {:else}
            <p class={{ del: r.kind === "-", add: r.kind === "+" }}><span class="n">{r.new ?? r.old}</span><span class="sign">{r.kind === "-" ? "−" : r.kind}</span><span>{r.text}</span></p>
          {/if}
        {/each}
      </div>
      {#if rows.length > MOST}<p class="small soft">{t("files.diff_cut", { n: MOST })}</p>{/if}
    {:else}
      <p>{t("files.diff_none")}</p>
    {/if}
    <div class="row">
      <button class="button main" disabled={busy} onclick={onsave}>{t("files.save_mine")}</button>
      <button class="button" disabled={busy} onclick={onclose}>{t("files.keep_editing")}</button>
      <button class="button danger" disabled={busy} onclick={onload}>{t("files.load_theirs")}</button>
    </div>
  </div>
</Dialog>

<style>
  .diff {
    max-height: 45dvh;
    overflow-y: auto;
    scrollbar-width: thin;
    border: 1px solid var(--field);
    border-radius: 6px;
    font-size: 0.8125rem;
    line-height: 1.55;
  }
  .diff p {
    display: grid;
    grid-template-columns: 3.5rem 1.5rem minmax(0, 1fr);
    border-left: 4px solid transparent;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .diff .add {
    border-color: var(--ink);
    background: var(--raised);
    font-weight: 700;
  }
  .diff .del span:last-child {
    text-decoration: line-through;
    text-decoration-color: var(--soft);
  }
  .diff .n {
    padding-right: 0.6rem;
    color: var(--soft);
    text-align: right;
    font-weight: 400;
  }
  .n,
  .sign {
    display: inline-block;
    user-select: none;
  }
  .diff .gap {
    display: block;
    padding-left: 4rem;
    background: var(--raised);
    color: var(--soft);
  }
</style>
