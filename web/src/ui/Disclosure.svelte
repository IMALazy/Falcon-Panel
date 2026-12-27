<script lang="ts">
  import type { Snippet } from "svelte";
  import { slide } from "svelte/transition";
  import { unfold } from "../lib/motion";

  // Things needed now and then, folded away until asked for.
  let { title, children }: { title: string; children: Snippet } = $props();
  const uid = $props.id();
  let open = $state(false);
</script>

<div class="disclosure">
  <button type="button" aria-expanded={open} aria-controls={uid} onclick={() => (open = !open)}>
    <svg viewBox="0 0 12 12" width="12" aria-hidden="true"><path fill="currentColor" d="M3 0v12l7-5V5z" /></svg>
    {title}
  </button>
  <div id={uid}>{#if open}<div class="inside" transition:slide={unfold()}>{@render children()}</div>{/if}</div>
</div>

<style>
  button {
    display: flex;
    gap: 0.6rem;
    align-items: center;
    min-height: 44px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-weight: 650;
    text-align: left;
    cursor: pointer;
  }
  button:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  svg {
    flex: none;
    transition: transform var(--smooth) var(--ease);
  }
  [aria-expanded="true"] svg {
    transform: rotate(90deg);
  }
  .inside {
    padding-top: 0.4rem;
  }
</style>
