<script lang="ts">
  import type { Status } from "../lib/api";
  import { lang, t } from "../lib/i18n.svelte";
  import { pace } from "../lib/ticks";

  // How well a running server keeps up, in numbers and in a sentence.
  let { tick }: { tick: NonNullable<Status["tick"]> } = $props();
  const how = $derived(pace(tick));
  const show = (n: number) => n.toLocaleString(lang.value, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
</script>

<div>
  <div class="pair">
    <div>
      <p class="soft">{t("stat.tps")}</p>
      <p class={["big num", how]}>{show(tick.tps)}</p>
    </div>
    {#if tick.mspt !== undefined}
      <div>
        <p class="soft">{t("stat.mspt")}</p>
        <p class="big num">{show(tick.mspt)}</p>
      </div>
    {/if}
  </div>
  <p class="small soft">{t(`tick.${how}`)}</p>
</div>

<style>
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
  }
  .big {
    font-size: 1.25rem;
    font-weight: 700;
  }
  .slow {
    color: var(--busy);
  }
  .bad {
    color: var(--bad);
  }
</style>
