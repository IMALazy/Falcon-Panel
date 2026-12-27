<script lang="ts">
  import { untrack, type Snippet } from "svelte";

  // A button for work that takes a moment. The word, the bars and the check
  // share one place, so the button keeps its size. wait is said next to the
  // bars when the work can take long; told is said when it went well, for forms
  // that stay on the page.
  let { busy, failed = false, wait = "", told = "", class: kind = "main", type = "submit", disabled = false, onclick, children }: { busy: boolean; failed?: boolean; wait?: string; told?: string; class?: string; type?: "submit" | "button"; disabled?: boolean; onclick?: () => void; children: Snippet } = $props();
  let done = $state(false);
  let was = false;

  $effect(() => {
    const now = busy;
    const good = was && !now && untrack(() => !!told && !failed);
    was = now;
    done = good;
    if (!good) return;
    const timer = setTimeout(() => (done = false), 2000);
    return () => clearTimeout(timer);
  });

  // Not switched off while it works, or the keyboard would lose its place.
  function press(e: MouseEvent) {
    if (busy || (done && disabled)) return e.preventDefault();
    onclick?.();
  }
</script>

<button {type} class={["button", kind, { busy, done }]} disabled={disabled && !busy && !done} aria-disabled={busy || undefined} aria-busy={busy} onclick={press}>
  <span class="word" aria-hidden={done}>{@render children()}</span>
  <span class="work" aria-hidden={!busy}>
    <svg viewBox="0 0 26 14" width="26" height="14" aria-hidden="true"><path d="M4 0h5L5 14H0z" /><path d="M12.5 0h5l-4 14h-5z" /><path d="M21 0h5l-4 14h-5z" /></svg>{wait}
  </span>
  {#if told}<span class="told" aria-hidden={!done}><svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path pathLength="1" d="M1.5 6.5 4.5 9.5 10.5 2.5" /></svg>{told}</span>{/if}
</button>
{#if told}<span class="unseen" role="status">{done ? told : ""}</span>{/if}

<style>
  button {
    display: inline-grid;
  }
  button > span {
    grid-area: 1 / 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    transition:
      opacity var(--quick),
      transform var(--smooth) var(--ease);
  }
  .work,
  .told {
    opacity: 0;
    transform: translateY(6px);
  }
  .busy {
    cursor: progress;
  }
  /* Work that is over at once does not flicker. */
  .busy > .word,
  .busy > .work {
    transition-delay: 0.15s;
  }
  .busy > .word,
  .done > .word {
    opacity: 0;
    transform: translateY(-6px);
  }
  .busy > .work,
  .done > .told {
    opacity: 1;
    transform: none;
  }
  .work path {
    fill: currentColor;
  }
  .busy > .work path {
    animation: turn 0.9s infinite;
  }
  .work path:nth-child(2) {
    animation-delay: 0.15s !important;
  }
  .work path:nth-child(3) {
    animation-delay: 0.3s !important;
  }
  @keyframes turn {
    0%,
    60%,
    100% {
      opacity: 0.3;
    }
    25% {
      opacity: 1;
    }
  }
  .told path {
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-dasharray: 1;
    stroke-dashoffset: 1;
  }
  .done > .told path {
    stroke-dashoffset: 0;
    transition: stroke-dashoffset 0.25s 0.08s var(--ease);
  }
</style>
