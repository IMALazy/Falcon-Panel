<script lang="ts">
  import type { Progress } from "../lib/api";
  import { bytes, t } from "../lib/i18n.svelte";
  let { value, label: own }: { value: Pick<Progress, "done" | "total"> & { step?: Progress["step"] }; label?: string } = $props();
  const label = $derived(own ?? (value.step ? t(`progress.${value.step}`) : ""));
  const share = $derived(value.total ? Math.min(100, (value.done / value.total) * 100) : null);
</script>

<div class="progress">
  <div class={["bar", { unknown: share === null }]} role="progressbar" aria-label={label} aria-valuemin="0" aria-valuemax="100" aria-valuenow={share === null ? undefined : Math.round(share)}>
    <span style:transform={share === null ? undefined : `translateX(${share - 100}%)`}></span>
  </div>
  <p class="small num">{label} {value.total ? `${bytes(value.done)} / ${bytes(value.total)}` : ""}</p>
</div>

<style>
  .bar {
    height: 8px;
    margin: 0.35rem 0;
    background: var(--line);
    clip-path: polygon(0 0, 100% 0, calc(100% - 5px) 100%, 0 100%);
    overflow: hidden;
  }
  span {
    display: block;
    height: 100%;
    background: var(--busy-fill);
    clip-path: polygon(0 0, 100% 0, calc(100% - 5px) 100%, 0 100%);
    transition: transform 0.4s linear;
  }
  /* The end is not known, so it only shows that work goes on. */
  .unknown span {
    width: calc(100% + 28px);
    margin-left: -28px;
    background: repeating-linear-gradient(120deg, var(--busy-fill) 0 12px, transparent 12px 24.25px);
    clip-path: none;
    animation: on 1.2s linear infinite;
  }
  @keyframes on {
    to {
      transform: translateX(28px);
    }
  }
</style>
