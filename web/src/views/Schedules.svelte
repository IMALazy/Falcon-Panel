<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, why, type Perm, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { dayName, describe, fromCron, toCron, type When } from "../lib/cron";
  import { lang, t, when } from "../lib/i18n.svelte";

  let { server }: { server: Server } = $props();

  type Action = "backup" | "restart" | "start" | "stop" | "command";
  interface Schedule {
    id: number;
    name: string;
    cron: string;
    action: Action;
    command: string;
    keep: number;
    enabled: boolean;
    last_run: number;
    last_error: string;
    next_run: number;
  }

  const needs: Record<Action, Perm> = { backup: "backups", restart: "power", start: "power", stop: "power", command: "console_send" };
  const allowed = (a: Action) => server.perms.includes(needs[a]);
  const actions = $derived((Object.keys(needs) as Action[]).filter(allowed));

  let list = $state.raw<Schedule[] | null>(null);
  let offset = $state(0);
  let error = $state("");

  let editing = $state<number | null>(null); // 0 for a new one
  let form = $state({ name: "", action: "backup" as Action, command: "", keep: 7, enabled: true });
  let kind = $state<When["kind"]>("day");
  let every = $state(6);
  let time = $state("04:00");
  let day = $state(1);
  let cron = $state("");
  let formError = $state("");

  const base = $derived(`/servers/${server.id}/schedules`);
  const elsewhere = $derived(offset !== -new Date().getTimezoneOffset());
  const there = () => new Intl.DateTimeFormat(lang.value, { timeStyle: "short", timeZone: "UTC" }).format(Date.now() + offset * 60_000);

  async function load() {
    try {
      const r = await api<{ utc_offset: number; schedules: Schedule[] }>("GET", base);
      list = r.schedules;
      offset = r.utc_offset;
      error = "";
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(() => {
    load();
    const timer = setInterval(() => document.hidden || load(), 15_000);
    return () => clearInterval(timer);
  });

  function edit(s?: Schedule) {
    editing = s?.id ?? 0;
    formError = "";
    form = s ? { name: s.name, action: s.action, command: s.command, keep: s.keep || 7, enabled: s.enabled } : { name: actions[0] === "backup" ? t("sched.name_default") : "", action: actions[0], command: "", keep: 7, enabled: true };
    const w = fromCron(s?.cron ?? "0 4 * * *");
    kind = w.kind;
    cron = s?.cron ?? "0 4 * * *";
    if (w.kind === "hours") every = w.every;
    if (w.kind === "day" || w.kind === "week") time = w.time;
    if (w.kind === "week") day = w.day;
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    const at: When = kind === "hours" ? { kind, every } : kind === "day" ? { kind, time } : kind === "week" ? { kind, day, time } : { kind, cron };
    try {
      await api(editing ? "PUT" : "POST", editing ? `${base}/${editing}` : base, { ...form, cron: toCron(at) });
      editing = null;
      notify(t("app.saved"));
      await load();
    } catch (e) {
      formError = explain(e);
    }
  }

  async function run(s: Schedule) {
    try {
      await api("POST", `${base}/${s.id}/run`);
      notify(t("sched.started"));
      setTimeout(load, 1500);
    } catch (e) {
      notify(explain(e), true);
    }
  }

  async function remove(s: Schedule) {
    if ((await ask({ title: t("sched.delete_title", { name: s.name }), body: s.action === "backup" ? t("sched.delete_body") : undefined, action: t("app.delete"), danger: true })) === null) return;
    try {
      await api("DELETE", `${base}/${s.id}`);
      notify(t("sched.deleted"));
      await load();
    } catch (e) {
      notify(explain(e), true);
    }
  }
</script>

<div class="stack">
  {#if editing !== null}
    <form class="narrow" onsubmit={save}>
      <h2>{t(editing ? "sched.edit_title" : "sched.create")}</h2>
      <div class="field">
        <label for="s-name">{t("sched.name")}</label>
        <input id="s-name" bind:value={form.name} required maxlength="50" />
      </div>
      <div class="field">
        <label for="s-action">{t("sched.action")}</label>
        <select id="s-action" bind:value={form.action}>
          {#each actions as a (a)}<option value={a}>{t(`do.${a}`)}</option>{/each}
        </select>
      </div>
      {#if form.action === "command"}
        <div class="field">
          <label for="s-command">{t("sched.command")}</label>
          <input id="s-command" class="mono" bind:value={form.command} required maxlength="1000" placeholder="say Halo semua" autocapitalize="none" spellcheck="false" />
        </div>
      {:else if form.action === "backup"}
        <div class="field">
          <label for="s-keep">{t("sched.keep")}</label>
          <input id="s-keep" type="number" min="1" max="100" bind:value={form.keep} required />
          <p class="hint">{t("sched.keep_hint")}</p>
        </div>
      {/if}
      <div class="field">
        <label for="s-when">{t("sched.when")}</label>
        <select id="s-when" bind:value={kind}>
          <option value="hours">{t("sched.hours")}</option>
          <option value="day">{t("sched.day")}</option>
          <option value="week">{t("sched.week")}</option>
          <option value="cron">{t("sched.cron")}</option>
        </select>
      </div>
      {#if kind === "hours"}
        <div class="field">
          <label for="s-every">{t("sched.every")}</label>
          <select id="s-every" bind:value={every}>
            {#each [1, 2, 3, 4, 6, 8, 12] as n (n)}<option value={n}>{n}</option>{/each}
          </select>
        </div>
      {:else if kind === "cron"}
        <div class="field">
          <label for="s-cron">Cron</label>
          <input id="s-cron" class="mono" bind:value={cron} required />
          <p class="hint">{t("sched.cron_hint")}</p>
        </div>
      {:else}
        {#if kind === "week"}
          <div class="field">
            <label for="s-day">{t("sched.weekday")}</label>
            <select id="s-day" bind:value={day}>
              {#each [1, 2, 3, 4, 5, 6, 0] as d (d)}<option value={d}>{dayName(d)}</option>{/each}
            </select>
          </div>
        {/if}
        <div class="field">
          <label for="s-time">{t("sched.time")}</label>
          <input id="s-time" type="time" bind:value={time} required />
        </div>
      {/if}
      {#if elsewhere}<p class="small">{t("sched.zone", { time: there() })}</p>{/if}
      <label class="check"><input type="checkbox" bind:checked={form.enabled} /> <span>{t("sched.enabled")}</span></label>
      {#if formError}<p class="error" role="alert">{formError}</p>{/if}
      <div class="row">
        <button class="button main">{t("sched.save")}</button>
        <button class="button" type="button" onclick={() => (editing = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if list}
      <div class="top">
        <p class="soft">{list.length ? "" : t("sched.empty")}</p>
        {#if actions.length}<button class="button main" onclick={() => edit()}>{t("sched.create")}</button>{/if}
      </div>
      {#if list.length}
        <ul class="rows">
          {#each list as s (s.id)}
            <li>
              <div>
                <strong>{s.name}</strong>
                <p>{t(`do.${s.action}`)}{#if s.command}: <span class="mono small">{s.command}</span>{/if}</p>
                <p class="small soft">{describe(s.cron)}. {s.enabled ? t("sched.next", { time: when(s.next_run) }) : t("sched.off")}.</p>
                {#if s.last_run}
                  <p class={["small", s.last_error ? "error" : "soft"]}>{s.last_error ? t("sched.last_bad", { time: when(s.last_run), why: why(s.last_error) }) : t("sched.last_ok", { time: when(s.last_run) })}</p>
                {/if}
              </div>
              {#if allowed(s.action)}
                <div class="row">
                  <button class="button small-button" onclick={() => run(s)}>{t("sched.run")}</button>
                  <button class="button small-button" onclick={() => edit(s)}>{t("sched.edit")}</button>
                  <button class="button small-button danger" onclick={() => remove(s)}>{t("app.delete")}</button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  {/if}
</div>
