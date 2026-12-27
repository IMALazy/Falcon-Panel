<script lang="ts">
  import { api, ApiError, explain, type User } from "../lib/api";
  import { session } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Submit from "../ui/Submit.svelte";
  import Gate from "../ui/Gate.svelte";
  import Field from "../ui/Field.svelte";
  import Password from "../ui/Password.svelte";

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
      session.user = await api<User>("POST", "/login", { username, password });
    } catch (e) {
      error = explain(e);
      wrong = e instanceof ApiError && e.code === "wrong_login";
    }
    busy = false;
  }
</script>

<Gate>
  <h1>{t("login.title")}</h1>
  <form onsubmit={submit}>
    <Field id="username" refused={wrong} label={t("field.username")}>
      <input id="username" bind:value={username} required autocomplete="username" autocapitalize="none" spellcheck="false" />
    </Field>
    <Field id="password" refused={wrong} label={t("field.password")}>
      <Password id="password" bind:value={password} required autocomplete="current-password" />
    </Field>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <Submit {busy}>{t("login.submit")}</Submit>
  </form>
  <p class="small soft">{t("login.forgot")} <code>falcon reset-password {username || "USERNAME"}</code></p>
</Gate>
