<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "../lib/i18n.svelte";
  import Dialog from "./Dialog.svelte";
  import Icon from "./Icon.svelte";

  let { title, wide = false, onclose, children }: { title: string; wide?: boolean; onclose: () => void; children: Snippet } = $props();
  const id = $props.id();
</script>

<!-- A click beside it does not close it: that would throw away what was typed. -->
<Dialog titled={id} {wide} sheet {onclose}>
  <header>
    <h2 {id} tabindex="-1">{title}</h2>
    <button class="icon" type="button" aria-label={t("app.close")} title={t("app.close")} onclick={onclose}><Icon name="close" /></button>
  </header>
  <div class="body">{@render children()}</div>
</Dialog>

<style>
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 1rem 0.7rem 0.6rem 1.5rem;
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
