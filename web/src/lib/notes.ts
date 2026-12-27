// Reads a changelog written in Markdown, only as far as it takes to show it as
// plain text with headings and lists. Nothing in it becomes a link or HTML.

export interface Note {
  kind: "head" | "item" | "text";
  text: string;
}

const bare = (s: string) =>
  s
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/\*\*|__|`/g, "")
    .replace(/(^|\s)[*_]([^\s*_][^*_]*)[*_](?=\W|$)/g, "$1$2")
    .replace(/\\([\\*_#[\]()<>-])/g, "$1")
    .trim();

export function notes(s: string): Note[] {
  const out: Note[] = [];
  for (const line of s.split("\n")) {
    if (/^\s*([-*_=]\s*){3,}$|^\s*```/.test(line)) continue;
    const m = /^\s*(#{1,6}|[-*+•])\s+(.*)$/.exec(line);
    const text = bare(m ? m[2].replace(/\s#+\s*$/, "") : line);
    if (text) out.push({ kind: !m ? "text" : m[1][0] === "#" ? "head" : "item", text });
  }
  return out;
}
