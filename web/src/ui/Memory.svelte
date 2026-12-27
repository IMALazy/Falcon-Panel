<script lang="ts">
  import { gb, t } from "../lib/i18n.svelte";
  import Field from "./Field.svelte";
  let { value = $bindable(2048), total }: { value: number; total: number } = $props();
  // Half-gigabyte steps up to what the machine has.
  const max = $derived(Math.max(1024, Math.floor(total / 512) * 512));
  const high = $derived(total > 0 && value > total - 1024);
</script>

<Field id="memory" label={t("new.memory")} hint={high ? t("new.memory_high") : t("new.memory_hint", { total: gb(total) })} warn={high}>
  {#snippet aside()}<output class="num" for="memory">{gb(value)}</output>{/snippet}
  <input id="memory" class={{ high }} type="range" min="512" {max} step="512" bind:value aria-valuetext={gb(value)} style:--part="{((Math.min(value, max) - 512) / (max - 512)) * 100}%" />
</Field>

<style>
  input {
    --fill: var(--ink);
    width: 100%;
    height: 44px;
    margin: 0;
    background: none;
    appearance: none;
    cursor: pointer;
  }
  .high {
    --fill: var(--busy-fill);
  }
  input::-webkit-slider-runnable-track {
    height: 10px;
    background: linear-gradient(90deg, var(--fill) var(--part), var(--line) 0);
    clip-path: polygon(0 -20px, 100% -20px, 100% 0, calc(100% - 6px) 100%, 100% 40px, 0 40px);
  }
  input::-webkit-slider-thumb {
    width: 26px;
    height: 30px;
    margin-top: -10px;
    background: var(--ink);
    clip-path: polygon(30% 0, 100% 0, 70% 100%, 0 100%);
    appearance: none;
  }
  input::-moz-range-track {
    height: 10px;
    background: linear-gradient(90deg, var(--fill) var(--part), var(--line) 0);
  }
  input::-moz-range-thumb {
    width: 26px;
    height: 30px;
    border: 0;
    border-radius: 0;
    background: var(--ink);
    clip-path: polygon(30% 0, 100% 0, 70% 100%, 0 100%);
  }
</style>
