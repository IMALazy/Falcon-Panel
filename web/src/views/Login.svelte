<script lang="ts">
  import { tick } from "svelte";
  import { api, ApiError, explain, type User } from "../lib/api";
  import { session } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { passkeys, refused, use } from "../lib/passkey";
  import Submit from "../ui/Submit.svelte";
  import Gate from "../ui/Gate.svelte";
  import Field from "../ui/Field.svelte";
  import Password from "../ui/Password.svelte";

  let username = $state("");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);
  let wrong = $state(false);
  let otp = $state("");
  let asked = $state(false); // for the second step
  let field = $state<HTMLInputElement>();
  let key = $state(false);
  let wrongCode = $state(false);

  async function passkey() {
    key = true;
    error = "";
    try {
      session.user = await api<User>("PUT", "/login/passkey", await use(await api("POST", "/login/passkey")));
    } catch (e) {
      if (!refused(e)) error = e instanceof DOMException ? t("err.wrong_passkey") : explain(e);
    }
    key = false;
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    wrong = wrongCode = false;
    try {
      session.user = await api<User>("POST", "/login", { username, password, otp: asked ? otp : "" });
    } catch (e) {
      const code = e instanceof ApiError ? e.code : "";
      if (code === "otp_required") {
        asked = true;
        otp = "";
        await tick();
        field?.focus();
      } else {
        error = explain(e);
        wrong = code === "wrong_login";
        wrongCode = code === "wrong_otp";
      }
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
    {#if asked}
      <Field id="otp" refused={wrongCode} label={t("two.code")} hint={t("login.otp_hint")}>
        <input id="otp" bind:this={field} bind:value={otp} required autocomplete="one-time-code" autocapitalize="none" spellcheck="false" maxlength="20" />
      </Field>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <Submit {busy}>{t("login.submit")}</Submit>
  </form>
  {#if passkeys()}<div><Submit type="button" class="" busy={key} onclick={passkey}>{t("login.passkey")}</Submit></div>{/if}
  <p class="small soft">{t("login.forgot")} <code>falcon reset-password {username || "USERNAME"}</code></p>
</Gate>
