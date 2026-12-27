// Reads how the game writes a command down: "ban <targets> [<reason>]",
// "time (add|query|set)", "tp -> teleport".

export interface Command {
  text: string;
  about?: string;
}
export interface Next {
  words: string[]; // what can be typed as it is
  hints: string[]; // what has to be filled in
  alias: string;
}

// first takes the first piece off, keeping brackets together.
function first(s: string): string {
  let deep = 0;
  for (let i = 0; i < s.length; i++) {
    if ("([<".includes(s[i])) deep++;
    else if (")]>".includes(s[i])) deep--;
    else if (s[i] === " " && !deep) return s.slice(0, i);
  }
  return s;
}

function split(s: string): string[] {
  const out = [""];
  let deep = 0;
  for (const c of s) {
    if ("([<".includes(c)) deep++;
    else if (")]>".includes(c)) deep--;
    if (c === "|" && !deep) out.push("");
    else out[out.length - 1] += c;
  }
  return out;
}

// next is what may follow the words in before.
export function next(list: Command[], before: string): Next {
  const words = new Set<string>();
  const hints = new Set<string>();
  let alias = "";
  const take = (s: string) => {
    const one = first(s.trim());
    for (const part of split(one)) {
      const inner = part.slice(1, -1);
      if (/^[([]/.test(part)) take(inner);
      else if (/^<.*>$/.test(part)) {
        if (inner.includes("|")) split(inner).forEach((x) => words.add(x.trim()));
        else hints.add(inner);
      } else if (part && !/^\.+$/.test(part)) words.add(part);
    }
  };
  for (const { text } of list) {
    if (text !== before && !text.startsWith(before + " ")) continue;
    const rest = text.slice(before.length).trim();
    if (rest.startsWith("-> ")) alias = rest.slice(3).trim();
    else if (rest) take(rest);
  }
  return { words: [...words], hints: [...hints], alias: /^[^\s.]+$/.test(alias) ? alias : "" };
}

// online guesses from the log who is playing right now.
export function online(lines: string[]): string[] {
  const names = new Set<string>();
  for (const l of lines) {
    const m = /[\]:] (\.?\w{2,32}) (joined|left) the game$/.exec(l);
    if (m?.[2] === "joined") names.add(m[1]);
    else if (m) names.delete(m[1]);
  }
  return [...names].sort();
}

const MODES = ["survival", "creative", "adventure", "spectator"];

// known gives real values for what has to be filled in, where there are any.
export function known(hint: string, players: string[]): string[] {
  if (/^(targets?|players?|victims?|destination|name)$/i.test(hint)) return hint === "name" ? players : [...players, "@a", "@p", "@r"];
  return /^gamemode$/i.test(hint) ? MODES : [];
}

// typed is a player's name as it goes into a command, or "" for what cannot be
// one. Bedrock allows spaces; a team's prefix before a Java name is left out.
export function typed(name: string, bedrock: boolean): string {
  if (bedrock) return /^[\p{L}\p{N}_. -]{1,40}$/u.test(name) ? (/^[\w.]+$/.test(name) ? name : `"${name}"`) : "";
  const last = name.trim().split(" ").at(-1) ?? "";
  return /^[.*]?\w{1,32}$/.test(last) ? last : "";
}
