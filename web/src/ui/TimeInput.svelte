<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import Select from "./Select.svelte";

  // A time of day as "04:00", always on a 24-hour clock.
  let { id, value = $bindable() }: { id: string; value: string } = $props();

  const two = (n: number) => String(n).padStart(2, "0");
  const range = (n: number, by: number) => Array.from({ length: n / by }, (_, i) => two(i * by));
  const option = (v: string) => ({ value: v, label: v });
  const hour = $derived(value.slice(0, 2));
  const minute = $derived(value.slice(3, 5));
  // Every five minutes, and whatever was set before.
  const minutes = $derived([...new Set([...range(60, 5), minute])].sort());
</script>

<div>
  <Select {id} bind:value={() => hour, (v) => (value = `${v}:${minute}`)} options={range(24, 1).map(option)} />
  <span aria-hidden="true">:</span>
  <Select label={t("form.minute")} bind:value={() => minute, (v) => (value = `${hour}:${v}`)} options={minutes.map(option)} />
</div>

<style>
  div {
    display: grid;
    grid-template-columns: 6rem auto 6rem;
    gap: 0.5rem;
    align-items: center;
    justify-content: start;
    font-variant-numeric: tabular-nums;
  }
  span {
    font-weight: 700;
  }
</style>
