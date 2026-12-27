<script lang="ts">
  import { api, explain, type User } from "../lib/api";
  import { session } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Gate from "../ui/Gate.svelte";

  let username = $state("");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      session.user = await api<User>("POST", "/login", { username, password });
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<Gate>
  <h1>{t("login.title")}</h1>
  <form onsubmit={submit}>
    <div class="field">
      <label for="username">{t("field.username")}</label>
      <input id="username" bind:value={username} required autocomplete="username" autocapitalize="none" spellcheck="false" />
    </div>
    <div class="field">
      <label for="password">{t("field.password")}</label>
      <input id="password" type="password" bind:value={password} required autocomplete="current-password" />
    </div>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button class="button main" disabled={busy}>{t("login.submit")}</button>
  </form>
  <p class="small soft">{t("login.forgot")} <code>falcon reset-password {username || "USERNAME"}</code></p>
</Gate>
