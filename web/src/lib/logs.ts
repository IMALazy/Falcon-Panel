import type { Line } from "./live.svelte";

export type Level = "all" | "warn" | "error";

// level is how a line is shown: by who wrote it, or by what it says.
export function level(l: Line): string {
  if (l.k) return l.k;
  if (/[/ ](ERROR|FATAL|SEVERE)\]|^\s+at |^Caused by|Exception/.test(l.s)) return "error";
  return /[/ ]WARN(ING)?\]/.test(l.s) ? "warn" : "";
}

// Warnings include errors, as someone looking for trouble wants both.
export const passes = (l: Line, only: Level) => only === "all" || level(l) === "error" || (only === "warn" && level(l) === "warn");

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
