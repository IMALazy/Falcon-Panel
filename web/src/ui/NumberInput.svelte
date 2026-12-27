<script lang="ts">
  import { t } from "../lib/i18n.svelte";

  let { id, value = $bindable(), min, max, required = false }: { id: string; value: number | string | null; min: number; max: number; required?: boolean } = $props();
  const n = $derived(value === null || value === "" ? null : Number(value));
  const move = (by: number) => (value = Math.max(min, Math.min(max, n === null ? min : n + by)));
</script>

<!-- The arrow keys do the same, so the buttons stay out of the tab order. -->
<div class="number control">
  <button type="button" tabindex="-1" aria-label={t("form.less")} disabled={n !== null && n <= min} onclick={() => move(-1)}><svg viewBox="0 0 12 12" width="12" aria-hidden="true"><path fill="currentColor" d="M1 5h11l-1 2H0z" /></svg></button>
  <input {id} type="number" inputmode="numeric" {min} {max} {required} bind:value />
  <button type="button" tabindex="-1" aria-label={t("form.more")} disabled={n !== null && n >= max} onclick={() => move(1)}><svg viewBox="0 0 12 12" width="12" aria-hidden="true"><path fill="currentColor" d="M5 0h2v5h5l-1 2H7v5H5V7H0l1-2h4z" /></svg></button>
</div>

<style>
  .number {
    display: flex;
    max-width: 14rem;
    padding: 0 12px 0 0;
  }
  .number input:not([type="checkbox"]) {
    flex: 1;
    min-width: 0;
    min-height: 42px;
    padding: 0;
    border: 0;
    background: none;
    filter: none; /* the box around it shows the focus */
    text-align: center;
    font-variant-numeric: tabular-nums;
    appearance: textfield;
  }
  input::-webkit-inner-spin-button {
    appearance: none;
  }
  button {
    display: grid;
    place-items: center;
    flex: none;
    width: 44px;
    border: 0;
    background: none;
    color: var(--ink);
    cursor: pointer;
  }
  button:hover:not(:disabled) {
    background: var(--line);
  }
  button:active:not(:disabled) {
    background: var(--ink);
    color: var(--on-ink);
  }
  button:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
</style>
