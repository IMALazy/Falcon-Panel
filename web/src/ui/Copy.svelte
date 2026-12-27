<script lang="ts">
  import { copy, notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";

  // Copies text and says so in its own place, where the eye already is.
  let { text, class: kind = "link" }: { text: string; class?: string } = $props();
  let done = $state(false);
  let timer = 0;

  async function press() {
    if (!(await copy(text))) return notify(t("app.copy_failed"), true);
    done = true;
    clearTimeout(timer);
    timer = window.setTimeout(() => (done = false), 2000);
  }
</script>

<button type="button" class={[kind, "copy", { done }]} onclick={press}>
  <span class="ask" aria-hidden={done}>{t("app.copy")}</span>
  <span class="told" aria-hidden={!done}><svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path pathLength="1" d="M1.5 6.5 4.5 9.5 10.5 2.5" /></svg>{t("app.copied")}</span>
</button>
<span class="said" role="status">{done ? t("app.copied") : ""}</span>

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
  path {
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-dasharray: 1;
    stroke-dashoffset: 1;
  }
  .done path {
    stroke-dashoffset: 0;
    transition: stroke-dashoffset 0.25s 0.08s var(--ease);
  }
  .said {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
</style>
