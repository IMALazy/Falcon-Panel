<script lang="ts">
  import { SPAN } from "../lib/events";
  import { lang } from "../lib/i18n.svelte";

  // One measure over time. The scale is fixed from 0 to max, so a flat line
  // near the top really means "nearly full". end is the time at its right side,
  // and mark a moment to point out.
  let { label, points, max, format, end, mark = null, note = "" }: { label: string; points: { t: number; v: number }[]; max: number; format: (v: number) => string; end: number; mark?: number | null; note?: string } = $props();

  const W = 300;
  const H = 64;
  let hover = $state<number | null>(null);

  const x = (t: number) => W - ((end - t) / SPAN) * W;
  const y = (v: number) => H - 1 - (Math.min(v, max) / max) * (H - 3);
  const line = $derived(points.map((p) => `${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`).join(" "));
  const shown = $derived(hover === null ? points.at(-1) : points[hover]);

  function track(e: PointerEvent) {
    const r = (e.currentTarget as Element).getBoundingClientRect();
    const px = ((e.clientX - r.left) / r.width) * W;
    let best = 0;
    points.forEach((p, i) => {
      if (Math.abs(x(p.t) - px) < Math.abs(x(points[best].t) - px)) best = i;
    });
    hover = points.length ? best : null;
  }
</script>

<div class="graph">
  <p class="head">
    <span class="soft">{label}</span>
    <strong class="num">{shown ? format(shown.v) : "–"}</strong>
  </p>
  <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label="{label}: {shown ? format(shown.v) : '–'}" onpointermove={track} onpointerleave={() => (hover = null)}>
    <line x1="0" x2={W} y1={H - 0.5} y2={H - 0.5} class="base" />
    {#if points.length > 1}<polyline points={line} />{/if}
    {#if mark !== null}<line x1={x(mark)} x2={x(mark)} y1="0" y2={H} class="mark" />{/if}
    {#if hover !== null && shown}<line x1={x(shown.t)} x2={x(shown.t)} y1="0" y2={H} class="cross" />{/if}
  </svg>
  <p class="small soft num">{hover !== null && shown ? new Date(shown.t).toLocaleTimeString(lang.value) : note}&nbsp;</p>
</div>

<style>
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  strong {
    font-size: 1.25rem;
  }
  svg {
    display: block;
    width: 100%;
    height: 64px;
    touch-action: pan-y;
  }
  polyline {
    fill: none;
    stroke: var(--ink);
    stroke-width: 2;
    stroke-linejoin: round;
    vector-effect: non-scaling-stroke;
  }
  .base,
  .cross {
    stroke: var(--line);
    vector-effect: non-scaling-stroke;
  }
  .cross {
    stroke: var(--soft);
  }
  .mark {
    stroke: var(--ink);
    stroke-width: 2;
    stroke-dasharray: 4 3;
    vector-effect: non-scaling-stroke;
  }
</style>
