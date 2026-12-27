<script lang="ts">
  import { api, explain } from "../lib/api";
  import { notify, session, theme } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";

  let old = $state("");
  let fresh = $state("");
  let error = $state("");
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      await api("POST", "/password", { old, new: fresh });
      old = fresh = "";
      notify(t("account.changed"));
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<div class="page">
  <div class="narrow stack">
    <div>
      <h1>{t("account.title")}</h1>
      <p class="soft">{session.user?.username}</p>
    </div>
    <section class="stack">
      <h2>{t("account.look")}</h2>
      <div class="field">
        <label for="lang">{t("account.language")}</label>
        <select id="lang" bind:value={lang.value}>
          <option value="id">Bahasa Indonesia</option>
          <option value="en">English</option>
        </select>
      </div>
      <div class="field">
        <label for="theme">{t("account.theme")}</label>
        <select id="theme" bind:value={theme.value}>
          <option value="auto">{t("account.theme_auto")}</option>
          <option value="light">{t("account.theme_light")}</option>
          <option value="dark">{t("account.theme_dark")}</option>
        </select>
      </div>
    </section>
    <form onsubmit={submit}>
      <h2>{t("account.password")}</h2>
      <input type="text" autocomplete="username" value={session.user?.username} hidden />
      <div class="field">
        <label for="old">{t("account.old")}</label>
        <input id="old" type="password" bind:value={old} required autocomplete="current-password" />
      </div>
      <div class="field">
        <label for="new">{t("account.new")}</label>
        <input id="new" type="password" bind:value={fresh} required minlength="8" maxlength="256" autocomplete="new-password" aria-describedby="new-hint" />
        <p class="hint" id="new-hint">{t("field.password_hint")}</p>
      </div>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <button class="button main" disabled={busy}>{t("account.submit")}</button>
    </form>
  </div>
</div>

<style>
  .stack {
    gap: 1.4rem;
  }
  .narrow > section,
  .narrow > form {
    padding-top: 1.5rem;
    border-top: 1px solid var(--line);
  }
</style>
