<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { dissolve } from "../lib/motion";

  let { value = $bindable(), label, field = $bindable(), oninput, onkeydown }: { value: string; label: string; field?: HTMLInputElement; oninput?: () => void; onkeydown?: (e: KeyboardEvent) => void } = $props();

  function clear() {
    value = "";
    field?.focus();
    oninput?.();
  }
</script>

<div>
  <svg viewBox="0 0 16 16" width="16" aria-hidden="true"><path fill="none" stroke="currentColor" stroke-width="2" d="M10.5 10.5 15 15M12 6.5a5.5 5.5 0 1 1-11 0 5.5 5.5 0 0 1 11 0z" /></svg>
  <input type="search" bind:this={field} aria-label={label} placeholder={label} bind:value {oninput} {onkeydown} autocomplete="off" autocapitalize="none" spellcheck="false" enterkeyhint="search" />
  {#if value}
    <span class="gone" aria-hidden="true" out:dissolve>{value}</span>
    <button type="button" aria-label={t("form.clear")} onclick={clear}><svg viewBox="0 0 12 12" width="12" aria-hidden="true"><path stroke="currentColor" stroke-width="2" d="m1 1 10 10M11 1 1 11" /></svg></button>
  {/if}
</div>

<style>
  div {
    position: relative;
    min-width: 0;
  }
  div > svg {
    position: absolute;
    top: calc(50% - 8px);
    left: 0.8rem;
    pointer-events: none;
  }
  div input:not([type="checkbox"]) {
    padding: 0 3.6rem 0 2.45rem;
  }
  /* Only seen while it leaves, on top of the empty field. */
  .gone {
    position: absolute;
    inset: 0 3.6rem 0 2.45rem;
    display: flex;
    align-items: center;
    overflow: hidden;
    white-space: pre;
    pointer-events: none;
    visibility: hidden;
  }
  input::-webkit-search-cancel-button {
    appearance: none;
  }
  button {
    position: absolute;
    inset: 0 12px 0 auto;
    display: grid;
    place-items: center;
    width: 44px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--ink);
    cursor: pointer;
  }
  button:hover {
    color: var(--soft);
  }
  button:focus-visible {
    outline-offset: -4px;
  }
</style>
