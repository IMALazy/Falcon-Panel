import type { User } from "./api";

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
});

export function go(path: string) {
  location.hash = path;
}

export const session = $state<{ user: User | null; setup: boolean; sftp: number }>({ user: null, setup: false, sftp: 0 });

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

export type Theme = "auto" | "light" | "dark";
let current = $state<Theme>((localStorage.getItem("falcon.theme") as Theme | null) ?? "auto");
const apply = (v: Theme) => (document.documentElement.dataset.theme = v);
apply(localStorage.getItem("falcon.theme") as Theme | null ?? "auto");

export const theme = {
  get value() {
    return current;
  },
  set value(v: Theme) {
    current = v;
    localStorage.setItem("falcon.theme", v);
    apply(v);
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
