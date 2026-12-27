<script lang="ts">
  import type { Snippet } from "svelte";

  // For things that are on or off.
  let { checked = $bindable(false), onchange, children }: { checked?: boolean; onchange?: (on: boolean) => void; children: Snippet } = $props();
</script>

<label>
  <input type="checkbox" role="switch" bind:checked onchange={(e) => onchange?.(e.currentTarget.checked)} />
  <span>{@render children()}</span>
</label>

<style>
  label {
    display: flex;
    gap: 0.8rem;
    align-items: flex-start;
    width: fit-content;
    cursor: pointer;
  }
  input {
    position: relative;
    flex: none;
    width: 44px;
    height: 24px;
    margin: 0;
    border: 2px solid var(--field);
    border-radius: 6px;
    background: var(--raised);
    appearance: none;
    cursor: pointer;
    transition:
      background var(--quick),
      border-color var(--quick);
  }
  label:hover input {
    border-color: var(--ink);
  }
  input:checked {
    border-color: var(--ink);
    background: var(--ink);
  }
  input::before {
    content: "";
    position: absolute;
    inset: 3px auto 3px 3px;
    width: 18px;
    background: var(--field);
    clip-path: polygon(0 0, 100% 0, calc(100% - 5px) 100%, 0 100%);
    transition:
      transform var(--smooth) var(--ease),
      background var(--quick);
  }
  /* The feather turns around as it crosses. */
  input:checked::before {
    background: var(--on-ink);
    transform: translateX(16px) rotate(180deg);
  }
</style>
