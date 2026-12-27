<script lang="ts">
  import { copy, notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { say } from "../lib/tip.svelte";
  import Icon from "./Icon.svelte";

  // Copies text and says so in its own place, where the eye already is.
  // picture is for a tight spot: only an icon, which turns into a check.
  let { text, class: kind = "link", picture = false }: { text: string; class?: string; picture?: boolean } = $props();
  let button: HTMLButtonElement;
  let done = $state(false);
  let timer = 0;

  async function press() {
    if (!(await copy(text))) return notify(t("app.copy_failed"), true);
    done = true;
    if (picture) say(button, t("app.copied"));
    clearTimeout(timer);
    timer = window.setTimeout(() => (done = false), 2000);
  }
</script>

<button type="button" bind:this={button} class={[picture ? "icon" : kind, "copy", { done, picture }]} aria-label={picture ? t("app.copy") : undefined} onclick={press}>
  {#if picture}
    <span class="ask"><Icon name="copy" size={18} /></span>
    <span class="told"><Icon name="check" size={18} /></span>
  {:else}
    <span class="ask" aria-hidden={done}>{t("app.copy")}</span>
    <span class="told" aria-hidden={!done}><svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path pathLength="1" d="M1.5 6.5 4.5 9.5 10.5 2.5" /></svg>{t("app.copied")}</span>
  {/if}
</button>
<span class="unseen" role="status">{done ? t("app.copied") : ""}</span>

<style>
  /* Both words share one place, so nothing around the button moves. */
  .copy {
    display: inline-grid;
    align-items: center;
    justify-items: center;
  }
  .copy > span {
    grid-area: 1 / 1;
    transition:
      opacity var(--quick),
      transform var(--smooth) var(--ease);
  }
  .told {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    opacity: 0;
    transform: translateY(6px);
  }
  .done .told {
    opacity: 1;
    transform: none;
  }
  .done .ask {
    opacity: 0;
    transform: translateY(-6px);
  }
  /* The two pictures melt into each other on one spot. */
  .picture > span {
    transition:
      opacity var(--smooth) var(--ease),
      transform var(--smooth) var(--ease),
      filter var(--smooth) var(--ease);
  }
  .picture:not(.done) > .told,
  .picture.done > .ask {
    transform: scale(0.4);
    filter: blur(3px);
  }
  .copy:not(.picture) path {
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-dasharray: 1;
    stroke-dashoffset: 1;
  }
  .done:not(.picture) path {
    stroke-dashoffset: 0;
    transition: stroke-dashoffset 0.25s 0.08s var(--ease);
  }
</style>
