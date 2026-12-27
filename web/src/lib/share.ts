// Prepares a log for a public site.

export const MOST = 10 * 2 ** 20; // what mclo.gs takes
const LINES = 25_000;

const V4 = /(?<![\w.])(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)(?![\w]|\.\d)/g;
const V6 = /(?<![\w:.])(?:(?:[\da-f]{1,4}:){7}[\da-f]{1,4}|(?=[\da-f:]*::)[\da-f]{0,4}(?::[\da-f]{0,4}){2,7})(?![\w:])/gi;
// These say nothing about anyone.
const PLAIN = /^(?:127\.|0\.0\.0\.0$|::1?$)/;

// ready hides addresses, and keeps the end of a log that is too long, which is
// where a crash is.
export function ready(log: string): { text: string; hidden: number; lines: number; cut: boolean } {
  let hidden = 0;
  const cover = (ip: string) => (PLAIN.test(ip) ? ip : (hidden++, "[IP]"));
  let lines = log.trimEnd().split(/\r?\n/);
  let cut = lines.length > LINES;
  if (cut) lines = lines.slice(-LINES);
  let raw = new TextEncoder().encode(lines.join("\n"));
  if (raw.length > MOST) {
    raw = raw.subarray(raw.length - MOST);
    raw = raw.subarray(raw.indexOf(10) + 1);
    cut = true;
  }
  let text = new TextDecoder().decode(raw).replace(V4, cover).replace(V6, cover);
  // The cover is longer than the shortest IPv6 address.
  while (new TextEncoder().encode(text).length > MOST) text = text.slice(text.indexOf("\n") + 1);
  return { text, hidden, lines: text ? text.split("\n").length : 0, cut };
}

export interface Shared {
  id: string;
  url: string;
  token: string;
  expires: number; // in seconds
}

// The last link of each server is kept on this device, as only its token can
// delete the log again.
const key = (server: string) => `falcon.shared.${server}`;
export function last(server: string): Shared | null {
  try {
    const s = JSON.parse(localStorage.getItem(key(server)) ?? "null") as Shared | null;
    return s && s.expires * 1000 > Date.now() && /^https:\/\/mclo\.gs\/\w+$/.test(s.url) ? s : null;
  } catch {
    return null;
  }
}
export const keep = (server: string, s: Shared | null) => (s ? localStorage.setItem(key(server), JSON.stringify(s)) : localStorage.removeItem(key(server)));
