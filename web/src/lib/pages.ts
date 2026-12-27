// pages lists the page numbers to offer: the first, the last and those around
// the open one, with 0 for a gap. There are never more than slots of them, so
// the row keeps its width while someone walks through it.
export function pages(now: number, count: number, slots: number): number[] {
  if (count <= slots) return Array.from({ length: count }, (_, i) => i + 1);
  const inner = slots - 2;
  const from = Math.max(2, Math.min(now - Math.floor(inner / 2), count - inner));
  const row = [1, ...Array.from({ length: inner }, (_, i) => from + i), count];
  if (row[1] > 2) row[1] = 0;
  if (row[slots - 2] < count - 1) row[slots - 2] = 0;
  return row;
}
