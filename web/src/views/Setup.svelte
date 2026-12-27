<script lang="ts">
  import { api, ApiError, explain, type User } from "../lib/api";
  import { go, route, session } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Gate from "../ui/Gate.svelte";

  let code = $state(new URLSearchParams(route.path.split("?")[1] ?? "").get("code") ?? "");
  let username = $state("");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      session.user = await api<User>("POST", "/setup", { code, username, password });
      session.setup = false;
      go("/");
    } catch (e) {
      if (e instanceof ApiError && e.code === "already_set_up") session.setup = false;
      error = explain(e);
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
    <div class="field">
      <label for="code">{t("setup.code")}</label>
      <input id="code" bind:value={code} required autocomplete="off" autocapitalize="characters" spellcheck="false" aria-describedby="code-hint" />
      <p class="hint" id="code-hint">{t("setup.code_hint")}</p>
    </div>
    <div class="field">
      <label for="username">{t("field.username")}</label>
      <input id="username" bind:value={username} required minlength="3" maxlength="32" autocomplete="username" autocapitalize="none" spellcheck="false" aria-describedby="username-hint" />
      <p class="hint" id="username-hint">{t("field.username_hint")}</p>
    </div>
    <div class="field">
      <label for="password">{t("field.password")}</label>
      <input id="password" type="password" bind:value={password} required minlength="8" maxlength="256" autocomplete="new-password" aria-describedby="password-hint" />
      <p class="hint" id="password-hint">{t("field.password_hint")}</p>
    </div>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button class="button main" disabled={busy}>{t("setup.submit")}</button>
  </form>
</Gate>
