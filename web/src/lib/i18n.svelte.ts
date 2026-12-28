import en from "../i18n/en.json";

export type Key = keyof typeof en;
type Texts = Record<Key, string>;

// Every language, by its own name. Only the chosen one is downloaded; English is
// always there for when that fails. The type makes a missing key a build error.
const load = {
  en: async (): Promise<{ default: Texts }> => ({ default: en }),
  id: (): Promise<{ default: Texts }> => import("../i18n/id.json"),
  es: (): Promise<{ default: Texts }> => import("../i18n/es.json"),
  fr: (): Promise<{ default: Texts }> => import("../i18n/fr.json"),
  ja: (): Promise<{ default: Texts }> => import("../i18n/ja.json"),
  zh: (): Promise<{ default: Texts }> => import("../i18n/zh.json"),
};
export type Lang = keyof typeof load;
export const languages: { value: Lang; label: string }[] = [
  { value: "en", label: "English" },
  { value: "id", label: "Bahasa Indonesia" },
  { value: "es", label: "Español" },
  { value: "fr", label: "Français" },
  { value: "ja", label: "日本語" },
  { value: "zh", label: "简体中文" },
];
const known = (l: string | null): l is Lang => !!l && Object.hasOwn(load, l);

const saved = localStorage.getItem("falcon.lang");

let texts: Texts = en;
let current = $state<Lang>("en");
let wanted: Lang = "en";

// Chinese and Japanese share characters that are drawn differently, so the
// browser has to know which of the two it is showing.
async function use(v: Lang) {
  wanted = v;
  const got = (await load[v]()).default;
  if (wanted !== v) return; // another one was chosen meanwhile
  texts = got;
  current = v;
  document.documentElement.lang = v === "zh" ? "zh-Hans" : v;
}

// The page waits for this, so nobody sees it change language while it opens.
export const ready = use(known(saved) ? saved : "en").catch(() => {
  document.documentElement.lang = "en";
});

// suggest is the language this panel was installed in, for people who have not
// picked one. Without it, or without a connection, English stays.
export async function suggest(v: string) {
  if (!known(localStorage.getItem("falcon.lang")) && known(v)) await use(v).catch(() => {});
}

export const lang = {
  get value() {
    return current;
  },
};

export async function speak(v: Lang) {
  await use(v);
  if (current === v) localStorage.setItem("falcon.lang", v);
}

export function t(key: Key, vars: Record<string, string | number> = {}): string {
  void current; // the texts follow it
  return texts[key].replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? ""));
}

export const has = (key: string): key is Key => key in en;

export function gb(mb: number): string {
  const f = new Intl.NumberFormat(current, { maximumFractionDigits: 1 });
  const b = current === "fr" ? "o" : "B"; // French counts in octets
  if (mb > 0 && mb < 1) return `${Math.max(1, Math.round(mb * 1024))} K${b}`;
  return mb < 1024 ? `${Math.round(mb)} M${b}` : `${f.format(mb / 1024)} G${b}`;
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
