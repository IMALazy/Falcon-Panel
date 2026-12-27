<script lang="ts">
  import { api, ApiError, explain, type User } from "../lib/api";
  import { go, route, session } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Submit from "../ui/Submit.svelte";
  import Gate from "../ui/Gate.svelte";
  import Field from "../ui/Field.svelte";
  import Password from "../ui/Password.svelte";

  let code = $state(new URLSearchParams(route.path.split("?")[1] ?? "").get("code") ?? "");
  let username = $state("");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);
  let wrong = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    wrong = false;
    try {
      session.user = await api<User>("POST", "/setup", { code, username, password });
      session.setup = false;
      go("/");
    } catch (e) {
      if (e instanceof ApiError && e.code === "already_set_up") session.setup = false;
      error = explain(e);
      wrong = e instanceof ApiError && e.code === "wrong_code";
    }
    busy = false;
  }
</script>

<Gate>
  <div>
    <h1>{t("setup.title")}</h1>
    <p class="soft">{t("setup.lead")}</p>
  </div>
  <form onsubmit={submit}>
    <Field id="code" refused={wrong} label={t("setup.code")} hint={t("setup.code_hint")}>
      <input id="code" bind:value={code} required autocomplete="off" autocapitalize="characters" spellcheck="false" />
    </Field>
    <Field id="username" label={t("field.username")} hint={t("field.username_hint")}>
      <input id="username" bind:value={username} required minlength="3" maxlength="32" autocomplete="username" autocapitalize="none" spellcheck="false" />
    </Field>
    <Field id="password" label={t("field.password")} hint={t("field.password_hint")}>
      <Password id="password" bind:value={password} required minlength={8} maxlength={256} autocomplete="new-password" />
    </Field>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <Submit {busy}>{t("setup.submit")}</Submit>
  </form>
</Gate>
