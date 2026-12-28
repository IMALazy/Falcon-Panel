<script lang="ts">
  import { onMount } from "svelte";
  import { api, ApiError, explain, type Account } from "../lib/api";
  import { notify, session, theme } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Submit from "../ui/Submit.svelte";
  import Devices from "../ui/Devices.svelte";
  import Field from "../ui/Field.svelte";
  import Keys from "../ui/Keys.svelte";
  import Language from "../ui/Language.svelte";
  import Loading from "../ui/Loading.svelte";
  import Passkeys from "../ui/Passkeys.svelte";
  import Password from "../ui/Password.svelte";
  import Segments from "../ui/Segments.svelte";
  import TwoStep from "../ui/TwoStep.svelte";

  let safety = $state.raw<Account | null>(null);
  let failed = $state("");
  const load = () =>
    api<Account>("GET", "/account").then(
      (a) => ((safety = a), (failed = "")),
      (e) => (failed = explain(e)),
    );
  onMount(load);
  const reload = async () => void (await load());

  let old = $state("");
  let fresh = $state("");
  let error = $state("");
  let busy = $state(false);
  let wrong = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    wrong = false;
    try {
      await api("POST", "/password", { old, new: fresh });
      old = fresh = "";
      notify(t("account.changed"));
      await load();
    } catch (e) {
      error = explain(e);
      wrong = e instanceof ApiError && e.code === "wrong_password";
    }
    busy = false;
  }
</script>

<div class="stack">
  <p>{t("account.who")} <strong>{session.user?.username}</strong></p>
  <section class="stack">
    <h2>{t("account.look")}</h2>
    <div class="field">
      <label for="language">{t("account.language")}</label>
      <Language id="language" />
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
    <Field id="old" refused={wrong} label={t("account.old")}>
      <Password id="old" bind:value={old} required autocomplete="current-password" />
    </Field>
    <Field id="new" label={t("account.new")} hint={t("field.password_hint")}>
      <Password id="new" bind:value={fresh} required minlength={8} maxlength={256} autocomplete="new-password" />
    </Field>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <Submit {busy}>{t("account.submit")}</Submit>
  </form>
  {#if safety}
    <div class="part"><TwoStep account={safety} {reload} /></div>
    <div class="part"><Passkeys account={safety} {reload} /></div>
    <div class="part"><Devices account={safety} {reload} /></div>
    <div class="part"><Keys account={safety} {reload} /></div>
  {:else if failed}
    <p class="error" role="alert">{failed}</p>
  {:else}
    <Loading />
  {/if}
</div>

<style>
  .stack {
    gap: 1.4rem;
  }
  form,
  .part {
    padding-top: 1.5rem;
    border-top: 1px solid var(--line);
  }
</style>
