import { flushSync } from "svelte";
import { prefersReducedMotion } from "svelte/motion";
import { MediaQuery } from "svelte/reactivity";
import type { User } from "./api";
import { turned } from "./loading";

// Pages live after the '#', so any of them can be reloaded or bookmarked.
export const route = $state({ path: read() });

function read() {
  return location.hash.replace(/^#/, "") || "/";
}

// A page with unsaved work sets this. It says whether leaving is fine.
export const leaving: { check: null | (() => Promise<boolean>) } = { check: null };

addEventListener("hashchange", async () => {
  const to = read();
  if (to === route.path) return;
  if (leaving.check) {
    history.replaceState(null, "", "#" + route.path);
    if (!(await leaving.check())) return;
    leaving.check = null;
    history.replaceState(null, "", "#" + to);
  }
  route.path = to;
  turned();
});

export function go(path: string) {
  location.hash = path;
}

export const session = $state<{ user: User | null; setup: boolean; sftp: number; version: string }>({ user: null, setup: false, sftp: 0, version: "" });

// Where people can thank the author.
export const SUPPORT = "https://trakteer.id/imalazy/support";

// The server whose page is open, for the title of the window.
export const opened = $state({ name: "" });

export const toast = $state({ text: "", bad: false, n: 0 });
let timer = 0;
export function notify(text: string, bad = false) {
  toast.text = text;
  toast.bad = bad;
  toast.n++;
  clearTimeout(timer);
  timer = window.setTimeout(() => (toast.text = ""), bad ? 8000 : 3500);
}

export const themes = ["light", "dark", "oled", "auto"] as const;
export type Theme = (typeof themes)[number];
const device = new MediaQuery("prefers-color-scheme: dark");
const kept = localStorage.getItem("falcon.theme") as Theme;
let chosen = $state<Theme>(themes.includes(kept) ? kept : "auto");
document.documentElement.dataset.theme = chosen;

export const theme = {
  get dark() {
    return chosen === "auto" ? device.current : chosen !== "light";
  },
  get value() {
    return chosen;
  },
  // The new theme crosses the page from left to right; see app.css.
  set value(v: Theme) {
    const seen = (t: Theme) => (t !== "auto" ? t : device.current ? "dark" : "light");
    const same = seen(v) === seen(chosen);
    const change = () => {
      chosen = v;
      document.documentElement.dataset.theme = v;
      flushSync();
    };
    localStorage.setItem("falcon.theme", v);
    if (same || !document.startViewTransition || prefersReducedMotion.current) change();
    else document.startViewTransition(change);
  },
};

export async function copy(text: string): Promise<boolean> {
  // The clipboard API needs HTTPS, which a home panel often lacks.
  if (window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      /* fall through */
    }
  }
  const el = document.createElement("textarea");
  el.value = text;
  el.style.position = "fixed";
  el.style.opacity = "0";
  document.body.append(el);
  el.select();
  const ok = document.execCommand("copy");
  el.remove();
  return ok;
}
