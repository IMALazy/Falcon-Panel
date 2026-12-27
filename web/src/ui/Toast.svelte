<script lang="ts">
  import { toast } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { pop } from "../lib/motion";

  // A popover, moved to the top again for every message, so that it shows above
  // an open popup.
  let bar: HTMLElement;
  $effect(() => {
    toast.n;
    if (!toast.text) return;
    bar.hidePopover();
    bar.showPopover();
  });
</script>

<div class="toast" role="status" aria-live="polite" popover="manual" bind:this={bar}>
  {#if toast.text}
    <div class={["message", { bad: toast.bad }]} transition:pop>
      <p>{toast.text}</p>
      {#if toast.bad}<button aria-label={t("app.close")} onclick={() => (toast.text = "")}><svg viewBox="0 0 12 12" width="12" aria-hidden="true"><path stroke="currentColor" stroke-width="2" d="m1 1 10 10M11 1 1 11" /></svg></button>{/if}
    </div>
  {/if}
</div>

<style>
  .toast {
    position: fixed;
    inset: auto 1rem max(1rem, env(safe-area-inset-bottom));
    width: auto;
    margin: 0;
    padding: 0;
    border: 0;
    background: none;
    overflow: visible;
    pointer-events: none;
  }
  .toast:popover-open {
    display: grid;
    justify-items: center;
  }
  .message {
    display: flex;
    align-items: center;
    max-width: 36rem;
    padding: 0 2.2rem 0 1.2rem;
    background: var(--ink);
    color: var(--on-ink);
    font-weight: 600;
    clip-path: var(--cut);
  }
  p {
    padding: 0.7rem 0;
    overflow-wrap: anywhere;
  }
  .bad {
    background: #b51f1c;
    color: #fff;
  }
  button {
    display: grid;
    place-items: center;
    flex: none;
    width: 44px;
    height: 44px;
    margin-left: 0.4rem;
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
    pointer-events: auto;
  }
  /* An open dialog makes everything else unclickable; the message goes away by
     itself. */
  :global(html:has(dialog[open])) button {
    display: none;
  }
  button:hover {
    background: rgb(0 0 0 / 0.25);
  }
  button:focus-visible {
    outline: 3px solid currentColor;
    outline-offset: -6px;
  }
</style>
