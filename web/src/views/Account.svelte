<script lang="ts">
  import { api, explain } from "../lib/api";
  import { notify, session, theme } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import Field from "../ui/Field.svelte";
  import Password from "../ui/Password.svelte";
  import Segments from "../ui/Segments.svelte";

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
        <span class="label">{t("account.language")}</span>
        <Segments
          label={t("account.language")}
          bind:value={lang.value}
          options={[
            { value: "id", label: "Indonesia" },
            { value: "en", label: "English" },
          ]}
        />
      </div>
      <div class="field">
        <span class="label">{t("account.theme")}</span>
        <Segments
          label={t("account.theme")}
          bind:value={theme.value}
          options={[
            { value: "auto", label: t("account.theme_auto") },
            { value: "light", label: t("account.theme_light") },
            { value: "dark", label: t("account.theme_dark") },
          ]}
        />
      </div>
    </section>
    <form onsubmit={submit}>
      <h2>{t("account.password")}</h2>
      <input type="text" autocomplete="username" value={session.user?.username} hidden />
      <Field id="old" label={t("account.old")}>
        <Password id="old" bind:value={old} required autocomplete="current-password" />
      </Field>
      <Field id="new" label={t("account.new")} hint={t("field.password_hint")}>
        <Password id="new" bind:value={fresh} required minlength={8} maxlength={256} autocomplete="new-password" />
      </Field>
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
