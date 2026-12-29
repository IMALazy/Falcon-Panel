<script lang="ts">
  import { gb, t } from "../lib/i18n.svelte";
  import Field from "./Field.svelte";
  import NumberInput from "./NumberInput.svelte";

  // The most a server may use altogether. Java needs room besides the memory
  // that is set for the game. hard says that the system itself enforces it.
  let { value = $bindable(null), memory, hard = true }: { value: number | null; memory: number; hard?: boolean } = $props();
  const min = $derived(memory ? memory + 512 : 512);
  const good = $derived(memory ? memory + Math.max(1024, Math.ceil(memory / 4 / 512) * 512) : 2048);
</script>

<Field id="ram-limit" label={t("limit.memory")} hint={t(hard ? "limit.memory_hint" : "limit.memory_soft", { min: gb(min), good: gb(good) })} warn={!!value && !hard}>
  <NumberInput id="ram-limit" by={512} {min} max={1048576} bind:value={() => value, (v) => (value = v === null ? null : Number(v))} />
</Field>
