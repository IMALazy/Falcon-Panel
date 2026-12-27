<script lang="ts" module>
  // Where to return to. The browser forgets this when the button that opened a
  // dialog was switched off meanwhile, or when one dialog follows another.
  let back: HTMLElement | null = null;
  addEventListener("focusin", (e) => {
    if (e.target instanceof HTMLElement && !e.target.closest("dialog")) back = e.target;
  });
</script>

<script lang="ts">
  import type { Snippet } from "svelte";
  import { pop } from "../lib/motion";

  // titled is the id of the heading inside.
  let { titled, wide = false, danger = false, onclose, children }: { titled: string; wide?: boolean; danger?: boolean; onclose: () => void; children: Snippet } = $props();

  let gone = false;
  function show(el: HTMLDialogElement) {
    el.showModal();
    return () => {
      gone = true;
      el.close(); // gives the focus back to where it was
      if (document.activeElement === document.body && !document.querySelector("dialog:modal")) back?.focus();
    };
  }
  const leave = () => gone || onclose();
</script>

<dialog
  {@attach show}
  transition:pop|global
  class={{ wide, danger }}
  aria-labelledby={titled}
  onclose={leave}
  oncancel={(e) => {
    e.preventDefault(); // so that it can leave as smoothly as it came
    leave();
  }}
>
  {@render children()}
</dialog>

<style>
  dialog {
    width: min(100% - 2rem, 30rem);
    max-height: calc(100dvh - 2rem);
    padding: 1.9rem 1.5rem 1.5rem;
    border: 2px solid var(--ink);
    border-radius: 8px;
    background: var(--bg);
    color: var(--ink);
    overflow-y: auto;
    scrollbar-width: thin;
  }
  .wide {
    width: min(100% - 2rem, 56rem);
  }
  /* The falcon's cut, red when the answer cannot be taken back. */
  dialog::before {
    content: "";
    position: absolute;
    top: 0;
    left: 0;
    width: 6.5rem;
    height: 10px;
    background: var(--ink);
    clip-path: polygon(0 0, 100% 0, calc(100% - 10px) 100%, 0 100%);
  }
  .danger::before {
    background: var(--bad-fill);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / var(--veil, 0.6));
  }
</style>
