import type { User } from "./api";

// Pages live after the '#', so any of them can be reloaded or bookmarked.
export const route = $state({ path: read() });

function read() {
  return location.hash.replace(/^#/, "") || "/";
}
addEventListener("hashchange", () => (route.path = read()));

export function go(path: string) {
  location.hash = path;
}

export const session = $state<{ user: User | null; setup: boolean }>({ user: null, setup: false });

export const toast = $state({ text: "", bad: false });
let timer = 0;
export function notify(text: string, bad = false) {
  toast.text = text;
  toast.bad = bad;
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
