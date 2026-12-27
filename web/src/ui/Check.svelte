<script lang="ts">
  import type { Snippet } from "svelte";
  import { refuse } from "../lib/motion";
  import { complain } from "../lib/valid";

  // For choosing and agreeing. Something that is on or off is a Switch.
  // Without children it needs a label.
  let { checked = $bindable(false), some = false, required = false, label, onchange, children }: { checked?: boolean; some?: boolean; required?: boolean; label?: string; onchange?: (on: boolean) => void; children?: Snippet } = $props();
  let error = $state("");
</script>

<div oninvalidcapture={(e) => ((error = complain(e)), refuse(e.currentTarget))}>
  <label class={{ alone: !children }}>
    <input type="checkbox" bind:checked indeterminate={some} {required} aria-label={label} aria-invalid={error ? "true" : undefined} onchange={(e) => ((error = ""), onchange?.(e.currentTarget.checked))} />
    {#if children}<span>{@render children()}</span>{/if}
  </label>
  {#if error}<p class="error small" role="alert">{error}</p>{/if}
</div>

<style>
  label {
    display: flex;
    gap: 0.7rem;
    align-items: flex-start;
    width: fit-content;
    cursor: pointer;
  }
  /* The box is small; what can be pressed is not. */
  .alone {
    margin: -12px;
    padding: 12px;
  }
  input {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    margin: 2px 0 0;
    border: 2px solid var(--field);
    border-radius: 4px;
    background: var(--raised);
    appearance: none;
    cursor: pointer;
    transition:
      background var(--quick),
      border-color var(--quick);
  }
  .alone input {
    margin: 0;
  }
  label:hover input {
    border-color: var(--ink);
  }
  input:checked,
  input:indeterminate {
    border-color: var(--ink);
    background: var(--ink);
  }
  input[aria-invalid] {
    border-color: var(--bad);
  }
  input::before {
    content: "";
    width: 14px;
    height: 14px;
    /* The mark is drawn from the left, as a pen would. */
    background: linear-gradient(var(--on-ink), var(--on-ink)) 0 0 / 0% 100% no-repeat;
    clip-path: polygon(8% 52%, 22% 38%, 40% 56%, 78% 14%, 93% 27%, 41% 84%);
    transition: background-size var(--smooth) var(--ease);
  }
  input:indeterminate::before {
    clip-path: polygon(12% 40%, 92% 40%, 88% 60%, 8% 60%);
  }
  input:checked::before,
  input:indeterminate::before {
    background-size: 100% 100%;
  }
  .error {
    margin: 0.35rem 0 0 calc(20px + 0.7rem);
  }
</style>
