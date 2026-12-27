<script lang="ts">
  import { gb, t } from "../lib/i18n.svelte";
  let { value = $bindable(2048), total }: { value: number; total: number } = $props();
  // Half-gigabyte steps up to what the machine has.
  const max = $derived(Math.max(1024, Math.floor(total / 512) * 512));
  const high = $derived(total > 0 && value > total - 1024);
</script>

<div class="field">
  <label for="memory">{t("new.memory")} <output class="num" for="memory">{gb(value)}</output></label>
  <input id="memory" type="range" min="512" {max} step="512" bind:value aria-valuetext={gb(value)} aria-describedby="memory-hint" />
  <p class={["hint", { warn: high }]} id="memory-hint">{high ? t("new.memory_high") : t("new.memory_hint", { total: gb(total) })}</p>
</div>

<style>
  label {
    display: flex;
    justify-content: space-between;
  }
  input {
    width: 100%;
    height: 32px;
    margin: 0;
  }
  .hint.warn {
    color: var(--busy);
  }
</style>
