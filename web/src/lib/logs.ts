import type { Line } from "./live.svelte";

export type Level = "all" | "warn" | "error" | "chat" | "players" | "commands";

// level is how a line is shown: by who wrote it, or by what it says.
export function level(l: Line): string {
  if (l.k) return l.k;
  if (/[/ ](ERROR|FATAL|SEVERE)\]|^\s+at |^Caused by|Exception/.test(l.s)) return "error";
  return /[/ ]WARN(ING)?\]/.test(l.s) ? "warn" : "";
}

export interface Parts {
  time: string; // "[12:00:00]", or "[12:00:00 INFO]:" where that is all there is
  thread: string; // "Server thread/", the least useful part
  tag: string; // "INFO]:"
  text: string;
}

// parts takes a line of the game apart. With a tag, the line reads
// time + " [" + thread + tag + " " + text.
export function parts(s: string): Parts | null {
  const m = /^(\[[^\]]{0,40}\d\d:\d\d:\d\d[^\]]{0,20}\])(?:((?: ?\[[^\]]*\])*):)? /.exec(s);
  if (!m) return null;
  const text = s.slice(m[0].length);
  const tags = /^ ?\[([^\]]*\/)?([^\]/]*)\](.*)$/.exec(m[2] ?? "");
  if (!tags) return { time: m[0].trimEnd(), thread: "", tag: "", text };
  return { time: m[1], thread: tags[1] ?? "", tag: `${tags[2]}]${tags[3]}:`, text };
}

// kind is what a line tells about the players. Plugins may write chat their own
// way, and such lines are not recognised.
export function kind(l: Line): "" | "chat" | "players" | "commands" {
  if (l.k) return l.k === "cmd" ? "commands" : "";
  const p = parts(l.s);
  if (!p) return "";
  const text = p.text.replace(/^\[Not Secure\] /, "");
  if (/^(<[^>]+>|\[Server\]|\* \S+) /.test(text) || p.thread.startsWith("Async Chat")) return "chat";
  if (/ (joined|left) the game$|^\S+ lost connection: |^Player (dis)?connected: /.test(text)) return "players";
  if (/^\S+ issued server command: |^\[[^\]:]+: .+\]$/.test(text)) return "commands";
  return "";
}

// Warnings include errors, as someone looking for trouble wants both.
export function passes(l: Line, only: Level): boolean {
  if (only === "all") return true;
  if (only === "warn" || only === "error") return level(l) === "error" || level(l) === only;
  return kind(l) === only;
}

// One thing the server said: a line with the stack trace that belongs to it,
// and how often it was said in a row.
export interface Entry {
  n: number; // of its first line, so it stays the same while it repeats
  line: Line; // the latest one
  more: Line[]; // always shown below it
  rest: Line[]; // folded
  cause: Line | null; // what of the folded part is worth seeing
  times: number;
}

const stack = (s: string) => /^\s+at |^\s*\.\.\. \d+ (more|common)|^\s*(Caused by|Suppressed): /.test(s);
const thrown = (s: string) => /^(?:[\w$]+\.)+[\w$]*(?:Exception|Error|Throwable|Failure)\b/.test(s);

function belongs(s: string, line: Line, under: Line[]): boolean {
  if (stack(s)) return true;
  if (!under.length) return thrown(s) && /warn|error/.test(level(line));
  return /^\s+\S/.test(s) && under.some((l) => stack(l.s));
}

// entries puts the lines together. Only lines with a time are counted as
// repeats: the others are often drawings.
export function entries(lines: Line[]): Entry[] {
  const all: { line: Line; under: Line[] }[] = [];
  for (const l of lines) {
    const last = all.at(-1);
    if (last && !l.k && !last.line.k && belongs(l.s, last.line, last.under)) last.under.push(l);
    else all.push({ line: l, under: [] });
  }
  const out: Entry[] = [];
  let before = "";
  for (const { line, under } of all) {
    const p = line.k ? null : parts(line.s);
    const said = p ? [p.thread + p.tag + (p.tag ? "" : p.time.replace(/[\d:.-]+/g, "")) + p.text, ...under.map((l) => l.s)].join("\n") : "";
    const same = said !== "" && said === before;
    before = said;
    if (same) {
      const e = out.at(-1)!;
      e.line = line;
      e.times++;
      continue;
    }
    // Two lines are shorter than the button that would hide them.
    const top = under.length && thrown(under[0].s) ? 1 : 0;
    const fold = under.length - top > 2;
    const rest = fold ? under.slice(top) : [];
    out.push({ n: line.n, line, more: fold ? under.slice(0, top) : under, rest, cause: rest.findLast((l) => /^\s*Caused by/.test(l.s)) ?? null, times: 1 });
  }
  return out;
}

export const linesOf = (e: Entry) => [e.line, ...e.more, ...e.rest];

// pieces cuts a text around every match, so odd places hold the matches.
export function pieces(text: string, query: string): string[] {
  if (!query) return [text];
  return text.split(new RegExp(`(${query.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")})`, "giu"));
}

export const found = (text: string, query: string) => query !== "" && pieces(text, query).length > 1;

// step moves through the matches and starts over at either end. Lines leave
// the buffer all the time, so the current one may be gone.
export function step(matches: number[], now: number | null, by: 1 | -1): number | null {
  if (!matches.length) return null;
  const at = now === null ? -1 : matches.indexOf(now);
  if (at < 0) return matches.at(-1)!;
  return matches[(at + by + matches.length) % matches.length];
}

export interface Bit {
  text: string;
  href?: string;
  player?: string;
}

// Where the game itself puts a player's name. In chat only the sender is one.
const NAMES = [/^(?:\[Not Secure\] )?<([.*]?\w{1,32})> /, /^([.*]?\w{1,32}) (?:joined|left) the game$/, /^([.*]?\w{1,32}) lost connection: /, /^([.*]?\w{1,32}) issued server command: /, /^([.*]?\w{1,32})\[\/[^\]]*\] logged in with /, /^Player (?:dis)?connected: ([^,]{1,40}), xuid/];

// bits cuts what a line says into plain text, addresses and a player's name.
export function bits(text: string): Bit[] {
  const out: Bit[] = [];
  let rest = text;
  for (const r of NAMES) {
    const name = r.exec(text)?.[1];
    if (!name) continue;
    const at = text.indexOf(name, /^Player /.test(text) ? text.indexOf(": ") : 0);
    if (at) out.push({ text: text.slice(0, at) });
    out.push({ text: name, player: name });
    rest = text.slice(at + name.length);
    break;
  }
  let from = 0;
  for (const m of rest.matchAll(/https?:\/\/[^\s<>"'`]+/g)) {
    const url = m[0].replace(/[.,;:!?)\]}]+$/, "");
    if (!URL.canParse(url)) continue;
    if (m.index > from) out.push({ text: rest.slice(from, m.index) });
    out.push({ text: url, href: url });
    from = m.index + url.length;
  }
  if (from < rest.length) out.push({ text: rest.slice(from) });
  return out;
}
