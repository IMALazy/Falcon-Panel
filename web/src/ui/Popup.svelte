<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "../lib/i18n.svelte";
  import Icon from "./Icon.svelte";

  let { title, wide = false, onclose, children }: { title: string; wide?: boolean; onclose: () => void; children: Snippet } = $props();
  const id = $props.id();

  // Starts at the title: jumping into a field would open a phone's keyboard.
  function show(el: HTMLDialogElement) {
    el.showModal();
    el.querySelector("h2")?.focus();
  }
</script>

<!-- A click beside it does not close it: that would throw away what was typed. -->
<dialog class={["popup", { wide }]} aria-labelledby={id} {@attach show} {onclose}>
  <header>
    <h2 {id} tabindex="-1">{title}</h2>
    <button class="icon" type="button" aria-label={t("app.close")} title={t("app.close")} onclick={onclose}><Icon name="close" /></button>
  </header>
  <div class="body">{@render children()}</div>
</dialog>

<style>
  .popup {
    padding: 0;
    max-height: min(100dvh - 2rem, 54rem);
    overflow: hidden;
  }
  .popup[open] {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr);
  }
  .wide {
    width: min(100% - 2rem, 42rem);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.7rem 0.7rem 0.7rem 1.5rem;
    border-bottom: 1px solid var(--line);
  }
  h2 {
    outline: 0;
    overflow-wrap: anywhere;
  }
  .body {
    padding: 1.5rem;
    overflow-y: auto;
    overscroll-behavior: contain;
  }
</style>
