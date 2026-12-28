<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, why, type Perm, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { dayName, describe, fromCron, toCron, type When } from "../lib/cron";
  import { lang, t, when } from "../lib/i18n.svelte";
  import { quietly } from "../lib/loading";
  import { row, shift } from "../lib/motion";
  import { flip } from "svelte/animate";
  import Submit from "../ui/Submit.svelte";
  import Empty from "../ui/Empty.svelte";
  import Field from "../ui/Field.svelte";
  import Loading from "../ui/Loading.svelte";
  import NumberInput from "../ui/NumberInput.svelte";
  import Select from "../ui/Select.svelte";
  import Switch from "../ui/Switch.svelte";
  import TimeInput from "../ui/TimeInput.svelte";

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
  let busy = $state(false);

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
    const timer = setInterval(() => document.hidden || quietly(load), 15_000);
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
    busy = true;
    try {
      await api(editing ? "PUT" : "POST", editing ? `${base}/${editing}` : base, { ...form, cron: toCron(at) });
      editing = null;
      notify(t("app.saved"));
      await load();
    } catch (e) {
      formError = explain(e);
    }
    busy = false;
  }

  async function run(s: Schedule) {
    try {
      await api("POST", `${base}/${s.id}/run`);
      notify(t("sched.started"));
      setTimeout(() => quietly(load), 1500);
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
      <Field id="s-name" label={t("sched.name")}>
        <input id="s-name" bind:value={form.name} required maxlength="50" />
      </Field>
      <Field id="s-action" label={t("sched.action")}>
        <Select id="s-action" bind:value={form.action} options={actions.map((a) => ({ value: a, label: t(`do.${a}`) }))} />
      </Field>
      {#if form.action === "command"}
        <Field id="s-command" label={t("sched.command")}>
          <input id="s-command" class="mono" bind:value={form.command} required maxlength="1000" placeholder={t("sched.command_example")} autocapitalize="none" spellcheck="false" />
        </Field>
      {:else if form.action === "backup"}
        <Field id="s-keep" label={t("sched.keep")} hint={t("sched.keep_hint")}>
          <NumberInput id="s-keep" min={1} max={100} bind:value={() => form.keep, (v) => (form.keep = Number(v))} required />
        </Field>
      {/if}
      <Field id="s-when" label={t("sched.when")}>
        <Select
          id="s-when"
          bind:value={kind}
          options={[
            { value: "hours", label: t("sched.hours") },
            { value: "day", label: t("sched.day") },
            { value: "week", label: t("sched.week") },
            { value: "cron", label: t("sched.cron") },
          ]}
        />
      </Field>
      {#if kind === "hours"}
        <Field id="s-every" label={t("sched.every")}>
          <Select id="s-every" bind:value={every} options={[1, 2, 3, 4, 6, 8, 12].map((n) => ({ value: n, label: String(n) }))} />
        </Field>
      {:else if kind === "cron"}
        <Field id="s-cron" label="Cron" hint={t("sched.cron_hint")}>
          <input id="s-cron" class="mono" bind:value={cron} required />
        </Field>
      {:else}
        {#if kind === "week"}
          <Field id="s-day" label={t("sched.weekday")}>
            <Select id="s-day" bind:value={day} options={[1, 2, 3, 4, 5, 6, 0].map((d) => ({ value: d, label: dayName(d) }))} />
          </Field>
        {/if}
        <Field id="s-time" label={t("sched.time")}>
          <TimeInput id="s-time" bind:value={time} />
        </Field>
      {/if}
      {#if elsewhere}<p class="small">{t("sched.zone", { time: there() })}</p>{/if}
      <Switch bind:checked={form.enabled}>{t("sched.enabled")}</Switch>
      {#if formError}<p class="error" role="alert">{formError}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("sched.save")}</Submit>
        <button class="button" type="button" onclick={() => (editing = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if list?.length === 0}
      <Empty title={t("sched.empty")} about={t("sched.empty_about")}>
        {#if actions.length}<button class="button main" onclick={() => edit()}>{t("sched.create")}</button>{/if}
      </Empty>
    {:else if list}
      {#if actions.length}<div class="row"><button class="button main" onclick={() => edit()}>{t("sched.create")}</button></div>{/if}
      <ul class="rows">
        {#each list as s (s.id)}
          <li transition:row animate:flip={shift}>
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
    {:else if !error}
      <Loading />
    {/if}
  {/if}
</div>
