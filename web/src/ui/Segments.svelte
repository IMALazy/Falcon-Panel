<script lang="ts" generics="T extends string | boolean">
  import { marker } from "../lib/marker";

  // One choice out of a few, all in sight.
  let { label, value = $bindable(), options, onchange }: { label: string; value: T; options: { value: T; label: string }[]; onchange?: (v: T) => void } = $props();
  const uid = $props.id();
  // The mark is straight where it meets the frame and slanted where it meets
  // another choice, so a choice in the middle is a parallelogram.
  const at = $derived(options.findIndex((o) => o.value === value));
</script>

<div class="segments" role="radiogroup" aria-label={label} {@attach marker("label:has(:checked)", value)}>
  <span class="mark" style:--l={at > 0 ? "10px" : "0px"} style:--r={at < options.length - 1 ? "10px" : "0px"} aria-hidden="true"></span>
  {#each options as o (o.value)}
    <label><input type="radio" name={uid} value={o.value} bind:group={value} onchange={() => onchange?.(o.value)} />{o.label}</label>
  {/each}
</div>

<style>
  .segments {
    position: relative;
    display: inline-flex;
    max-width: 100%;
    width: fit-content;
    border: 2px solid var(--ink);
    border-radius: 6px;
    isolation: isolate;
    overflow: hidden;
  }
  .segments:has(:focus-visible) {
    outline: 3px solid var(--ink);
    outline-offset: 2px;
  }
  label {
    display: flex;
    align-items: center;
    min-height: 40px;
    padding: 0 1.15rem;
    font-weight: 650;
    text-align: center;
    word-break: keep-all; /* a Japanese or Chinese word stays whole */
    cursor: pointer;
    transition: color var(--quick);
  }
  @media (pointer: coarse), (max-width: 820px) {
    label {
      min-height: 44px;
    }
  }
  label:hover:not(:has(:checked)) {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  label:has(:checked) {
    color: var(--on-ink);
  }
  input {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: 0;
    opacity: 0;
    appearance: none;
  }
  .mark {
    position: absolute;
    z-index: -1;
    top: 0;
    bottom: 0;
    left: 0;
    /* Each slant is centred on the line between two choices. */
    width: calc(var(--w) + (var(--l) + var(--r)) / 2);
    background: var(--ink);
    clip-path: polygon(var(--l) 0, 100% 0, calc(100% - var(--r)) 100%, 0 100%);
    transform: translateX(calc(var(--x) - var(--l) / 2));
  }
  .segments:global([data-ready]) .mark {
    transition:
      transform var(--smooth) var(--ease),
      width var(--smooth) var(--ease),
      clip-path var(--smooth) var(--ease);
  }
</style>
