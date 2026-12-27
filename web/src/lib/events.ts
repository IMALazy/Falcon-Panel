import type { Line, Sample } from "./live.svelte";

// SPAN is how much time a graph shows.
export const SPAN = 10 * 60_000;

// recent finds where the graphs end, and what Falcon did in the time they
// show, newest first. Both times come from the machine's own clock.
export function recent(lines: Line[], stats: Sample[]): { end: number; events: Line[] } {
  const notes = lines.filter((l) => l.k === "sys");
  const end = Math.max(stats.at(-1)?.t ?? 0, notes.at(-1)?.t ?? 0);
  return { end, events: notes.filter((l) => l.t > end - SPAN).reverse() };
}
