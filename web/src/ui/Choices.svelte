<script lang="ts" generics="T extends string">
  // One choice where each option needs a sentence of its own.
  let { label, value = $bindable(), options, onchange }: { label: string; value: T; options: { value: T; label: string; about: string }[]; onchange?: (v: T) => void } = $props();
  const uid = $props.id();
</script>

<fieldset>
  <legend>{label}</legend>
  {#each options as o (o.value)}
    <label>
      <input type="radio" name={uid} value={o.value} bind:group={value} onchange={() => onchange?.(o.value)} />
      <span><strong>{o.label}</strong><br /><span class="soft small">{o.about}</span></span>
    </label>
  {/each}
</fieldset>

<style>
  fieldset {
    display: grid;
    gap: 3px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 0.35rem;
    font-weight: 650;
  }
  label {
    position: relative;
    display: block;
    padding: 0.8rem 1.6rem 0.8rem 3.1rem;
    border: 1px solid transparent;
    background:
      linear-gradient(to bottom right, var(--fill) 50%, transparent calc(50% + 1px)) 100% 0 / 14px 100% no-repeat,
      linear-gradient(var(--fill), var(--fill)) 0 0 / calc(100% - 13.5px) 100% no-repeat;
    background-origin: border-box;
    --fill: var(--raised);
    cursor: pointer;
  }
  label:hover,
  label:has(:checked) {
    --fill: color-mix(in srgb, var(--ink) 12%, var(--raised));
  }
  label:has(:focus-visible) {
    z-index: 1;
    outline: 3px solid var(--ink);
    outline-offset: 2px;
  }
  input {
    position: absolute;
    opacity: 0;
    appearance: none;
  }
  /* The feather marks the choice, as it marks a server in the list. */
  label::before,
  label::after {
    content: "";
    position: absolute;
    inset: 0 auto 0 0;
    width: 2.1rem;
    clip-path: polygon(0 0, 100% 0, 45% 100%, 0 100%);
  }
  label::before {
    background: var(--field);
  }
  label::after {
    background: var(--ink);
    transform: translateX(-100%);
    transition: transform var(--smooth) var(--ease);
  }
  label:has(:checked)::after {
    transform: none;
  }
  label {
    overflow: clip;
  }
</style>
