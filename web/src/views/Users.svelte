<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import { api, explain } from "../lib/api";
  import { notify, session } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import Submit from "../ui/Submit.svelte";
  import Field from "../ui/Field.svelte";
  import Loading from "../ui/Loading.svelte";
  import Password from "../ui/Password.svelte";
  import Switch from "../ui/Switch.svelte";

  interface User {
    id: number;
    username: string;
    admin: boolean;
    two_step: boolean;
  }
  let list = $state.raw<User[] | null>(null);
  let error = $state("");
  let adding = $state(false);
  let username = $state("");
  let password = $state("");
  let admin = $state(false);
  let formError = $state("");
  let busy = $state(false);

  async function load() {
    try {
      list = await api<User[]>("GET", "/users");
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(load);

  async function add(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      await api("POST", "/users", { username, password, admin });
      notify(t("users.created", { name: username }));
      adding = false;
      username = password = formError = "";
      admin = false;
      await load();
    } catch (e) {
      formError = explain(e);
    }
    busy = false;
  }

  async function change(job: Promise<unknown>, done: string) {
    try {
      await job;
      notify(done);
    } catch (e) {
      notify(explain(e), true);
    }
    await load();
  }

  async function setPassword(u: User) {
    const p = await ask({ title: t("users.reset_title", { name: u.username }), action: t("users.reset"), input: { label: t("field.password"), type: "password", hint: t("field.password_hint"), minlength: 8 } });
    if (p !== null) await change(api("PATCH", `/users/${u.id}`, { password: p }), t("users.changed", { name: u.username }));
  }

  async function setAdmin(u: User) {
    if (!u.admin && (await ask({ title: t("users.make_admin_title", { name: u.username }), body: t("users.make_admin_body"), action: t("users.make_admin") })) === null) return;
    await change(api("PATCH", `/users/${u.id}`, { admin: !u.admin }), t("users.changed", { name: u.username }));
  }

  async function twoStepOff(u: User) {
    if ((await ask({ title: t("users.two_step_title", { name: u.username }), body: t("users.two_step_body"), action: t("two.off"), danger: true })) !== null) await change(api("PATCH", `/users/${u.id}`, { two_step: false }), t("users.changed", { name: u.username }));
  }

  async function remove(u: User) {
    if ((await ask({ title: t("users.delete_title", { name: u.username }), body: t("users.delete_body"), action: t("app.delete"), danger: true })) !== null) await change(api("DELETE", `/users/${u.id}`), t("users.deleted", { name: u.username }));
  }
</script>

<div class="page stack">
  <div class="top">
    <h1>{t("app.users")}</h1>
    {#if !adding}<button class="button main" onclick={() => (adding = true)}>{t("users.add")}</button>{/if}
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if adding}
    <form class="narrow" onsubmit={add} autocomplete="off">
      <h2>{t("users.add")}</h2>
      <Field id="u-name" label={t("field.username")} hint={t("field.username_hint")}>
        <input id="u-name" bind:value={username} required minlength="3" maxlength="32" autocomplete="off" autocapitalize="none" spellcheck="false" />
      </Field>
      <Field id="u-pass" label={t("field.password")} hint={t("field.password_hint")}>
        <Password id="u-pass" bind:value={password} required minlength={8} maxlength={256} autocomplete="new-password" />
      </Field>
      <Switch bind:checked={admin}>{t("users.admin")}<br /><span class="soft small">{t("users.admin_hint")}</span></Switch>
      {#if formError}<p class="error" role="alert">{formError}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("users.add")}</Submit>
        <button class="button" type="button" onclick={() => (adding = false)}>{t("app.cancel")}</button>
      </div>
    </form>
  {/if}
  <p class="soft">{t("users.lead")}</p>
  {#if list}
    <ul class="rows">
      {#each list as u (u.id)}
        {const me = $derived(u.username === session.user?.username)}
        <li transition:row animate:flip={shift}>
          <div>
            <strong>{u.username}</strong>{#if me}&nbsp;<span class="soft">({t("users.you")})</span>{/if}
            <p class="small soft">{t(u.admin ? "users.admin" : "users.member")}{#if u.two_step}, {t("users.two_step")}{/if}</p>
          </div>
          {#if !me}
            <div class="row">
              <button class="button small-button" onclick={() => setPassword(u)}>{t("users.reset")}</button>
              {#if u.two_step}<button class="button small-button" onclick={() => twoStepOff(u)}>{t("two.off")}</button>{/if}
              <button class="button small-button" onclick={() => setAdmin(u)}>{t(u.admin ? "users.remove_admin" : "users.make_admin")}</button>
              <button class="button small-button danger" onclick={() => remove(u)}>{t("app.delete")}</button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {:else if !error}
    <Loading />
  {/if}
</div>
