import en from "../i18n/en.json";
import id from "../i18n/id.json";

export type Key = keyof typeof en;
export type Lang = "id" | "en";

// The type makes a key that is missing from either file a build error.
const texts: Record<Lang, Record<Key, string>> = { id, en };

function initial(): Lang {
  const saved = localStorage.getItem("falcon.lang");
  if (saved === "id" || saved === "en") return saved;
  // The first language of this device that Falcon speaks.
  for (const l of navigator.languages) {
    const short = l.slice(0, 2).toLowerCase();
    if (short === "id" || short === "en") return short;
  }
  return "en";
}

let current = $state<Lang>(initial());
document.documentElement.lang = initial();

export const lang = {
  get value() {
    return current;
  },
  set value(v: Lang) {
    current = v;
    localStorage.setItem("falcon.lang", v);
    document.documentElement.lang = v;
  },
};

export function t(key: Key, vars: Record<string, string | number> = {}): string {
  return texts[current][key].replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? ""));
}

export const has = (key: string): key is Key => key in en;

export function gb(mb: number): string {
  const f = new Intl.NumberFormat(current, { maximumFractionDigits: 1 });
  if (mb > 0 && mb < 1) return `${Math.max(1, Math.round(mb * 1024))} KB`;
  return mb < 1024 ? `${Math.round(mb)} MB` : `${f.format(mb / 1024)} GB`;
}

export const when = (ms: number) => new Intl.DateTimeFormat(current, { dateStyle: "medium", timeStyle: "short" }).format(ms);

export const date = (ms: number) => new Intl.DateTimeFormat(current, { dateStyle: "medium" }).format(ms);

export const bytes = (n: number) => gb(n / 2 ** 20);

export function duration(ms: number): string {
  const m = Math.floor(ms / 60000);
  const unit = (v: number, u: string) => new Intl.NumberFormat(current, { style: "unit", unit: u, unitDisplay: "long" }).format(v);
  if (m < 60) return unit(m, "minute");
  if (m < 1440) return `${unit(Math.floor(m / 60), "hour")} ${unit(m % 60, "minute")}`;
  return `${unit(Math.floor(m / 1440), "day")} ${unit(Math.floor(m / 60) % 24, "hour")}`;
}

export function ago(ms: number): string {
  const f = new Intl.RelativeTimeFormat(current, { numeric: "always" });
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) return f.format(-s, "second");
  if (s < 3600) return f.format(-Math.floor(s / 60), "minute");
  return f.format(-Math.floor(s / 3600), "hour");
}
