export interface Row {
  // " " for both, "-" only in the old text, "+" only in the new one, and "~"
  // where unchanged lines are left out.
  kind: " " | "-" | "+" | "~";
  text: string;
  old?: number;
  new?: number;
}

const AROUND = 3;
// Beyond this many differences the texts are shown as replaced, which is
// still true and takes no time.
const MOST = 1000;

// Line endings are left out: the editor writes its own.
const cut = (s: string) => s.split(/\r\n|\r|\n/);

// changes is Myers' algorithm. It returns the pairs of lines both texts share.
function shared(a: string[], b: string[]): [number, number][] {
  const v = new Map<number, number>([[1, 0]]);
  const trace: Map<number, number>[] = [];
  for (let d = 0; d <= Math.min(a.length + b.length, MOST); d++) {
    const before = new Map<number, number>();
    for (let k = -d - 1; k <= d + 1; k++) if (v.has(k)) before.set(k, v.get(k)!);
    trace.push(before);
    for (let k = -d; k <= d; k += 2) {
      const down = k === -d || (k !== d && (v.get(k - 1) ?? -1) < (v.get(k + 1) ?? -1));
      let x = down ? v.get(k + 1)! : v.get(k - 1)! + 1;
      while (x < a.length && x - k < b.length && a[x] === b[x - k]) x++;
      v.set(k, x);
      if (x >= a.length && x - k >= b.length) return walk(trace, a.length, b.length);
    }
  }
  return [];
}

function walk(trace: Map<number, number>[], x: number, y: number): [number, number][] {
  const out: [number, number][] = [];
  for (let d = trace.length - 1; d >= 0; d--) {
    const v = trace[d];
    const k = x - y;
    const down = k === -d || (k !== d && (v.get(k - 1) ?? -1) < (v.get(k + 1) ?? -1));
    const from = down ? k + 1 : k - 1;
    const px = d === 0 ? 0 : v.get(from)!;
    const py = d === 0 ? 0 : px - from;
    while (x > px && y > py) out.push([--x, --y]);
    x = px;
    y = py;
  }
  return out.reverse();
}

// diff lists what changes from the old text to the new one, with a few lines
// around each change. No rows means no line differs.
export function diff(before: string, after: string): Row[] {
  const a = cut(before);
  const b = cut(after);
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;

  const all: Row[] = [];
  let x = 0;
  let y = 0;
  const both = () => all.push({ kind: " ", text: a[x], old: ++x, new: ++y });
  while (x < head) both();
  const pairs = shared(a.slice(head, a.length - tail), b.slice(head, b.length - tail));
  for (const [i, j] of [...pairs, [a.length - tail - head, b.length - tail - head]]) {
    while (x < head + i) all.push({ kind: "-", text: a[x], old: ++x });
    while (y < head + j) all.push({ kind: "+", text: b[y], new: ++y });
    if (x < a.length - tail) both();
  }
  while (x < a.length) both();

  const near = new Uint8Array(all.length);
  all.forEach((r, i) => r.kind !== " " && near.fill(1, Math.max(0, i - AROUND), i + AROUND + 1));
  const out: Row[] = [];
  if (!near.includes(1)) return out;
  all.forEach((r, i) => {
    if (near[i]) out.push(r);
    else if (out.at(-1)?.kind !== "~") out.push({ kind: "~", text: "" });
  });
  return out;
}
