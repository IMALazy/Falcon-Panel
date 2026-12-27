import { lang, t } from "./i18n.svelte";

export type When = { kind: "hours"; every: number } | { kind: "day"; time: string } | { kind: "week"; day: number; time: string } | { kind: "cron"; cron: string };

const pad = (n: string | number) => String(n).padStart(2, "0");

export function toCron(w: When): string {
  if (w.kind === "cron") return w.cron;
  if (w.kind === "hours") return w.every === 1 ? "0 * * * *" : `0 */${w.every} * * *`;
  const [h, m] = w.time.split(":").map(Number);
  return `${m} ${h} * * ${w.kind === "week" ? w.day : "*"}`;
}

// fromCron recognises what the simple choices produce; the rest stays cron.
export function fromCron(cron: string): When {
  let m = /^0 (?:\*|\*\/(\d+)) \* \* \*$/.exec(cron);
  if (m && Number(m[1] ?? 1) <= 12) return { kind: "hours", every: Number(m[1] ?? 1) };
  m = /^(\d+) (\d+) \* \* (\*|[0-6])$/.exec(cron);
  if (!m) return { kind: "cron", cron };
  const time = `${pad(m[2])}:${pad(m[1])}`;
  return m[3] === "*" ? { kind: "day", time } : { kind: "week", day: Number(m[3]), time };
}

// 4 January 1970 was a Sunday.
export const dayName = (d: number) => new Intl.DateTimeFormat(lang.value, { weekday: "long", timeZone: "UTC" }).format(Date.UTC(1970, 0, 4 + d));

// "04:00" the way this language writes it.
function clock(time: string): string {
  const [h, m] = time.split(":").map(Number);
  return new Intl.DateTimeFormat(lang.value, { timeStyle: "short", timeZone: "UTC" }).format(Date.UTC(1970, 0, 1, h, m));
}

export function describe(cron: string): string {
  const w = fromCron(cron);
  switch (w.kind) {
    case "hours":
      return w.every === 1 ? t("sched.text_hour") : t("sched.text_hours", { n: w.every });
    case "day":
      return t("sched.text_day", { time: clock(w.time) });
    case "week":
      return t("sched.text_week", { day: dayName(w.day), time: clock(w.time) });
    case "cron":
      return w.cron;
  }
}
