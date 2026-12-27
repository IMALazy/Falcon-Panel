<script lang="ts">
  import type { Progress } from "../lib/api";
  import { bytes, t } from "../lib/i18n.svelte";
  // plain is only the bar, where the words stand next to it.
  let { value, label: own, plain = false }: { value: Pick<Progress, "done" | "total"> & { step?: Progress["step"] }; label?: string; plain?: boolean } = $props();
  const label = $derived(own ?? (value.step ? t(`progress.${value.step}`) : ""));
  const share = $derived(value.total ? Math.min(100, (value.done / value.total) * 100) : null);
  // The next step starts at nothing again. The bar jumps there: draining would
  // look like work being undone.
  let last = 0;
  const jump = $derived.by(() => {
    const back = (share ?? 0) < last;
    last = share ?? 0;
    return back;
  });
</script>

<div class="progress">
  <div class={["bar", { unknown: share === null }]} role="progressbar" aria-label={label} aria-valuemin="0" aria-valuemax="100" aria-valuenow={share === null ? undefined : Math.round(share)}>
    <span class={{ jump }} style:transform={share === null ? undefined : `translateX(${share - 100}%)`}></span>
  </div>
  {#if !plain}<p class="small num">{label} {value.total ? `${bytes(value.done)} / ${bytes(value.total)}` : ""}</p>{/if}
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
    transition: transform 0.4s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .jump {
    transition: none;
  }
  /* The end is not known, so a piece crosses the bar for as long as work goes on. */
  .unknown span {
    width: 40%;
    clip-path: polygon(8px 0, 100% 0, calc(100% - 8px) 100%, 0 100%);
    animation: cross 1.4s ease-in-out infinite;
  }
  @keyframes cross {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(250%);
    }
  }
  /* Standing still, a piece would look like a share that is done. */
  @media (prefers-reduced-motion: reduce) {
    .unknown span {
      width: 100%;
      opacity: 0.5;
    }
  }
</style>
