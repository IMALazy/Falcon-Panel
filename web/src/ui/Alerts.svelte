<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import Field from "./Field.svelte";
  import Submit from "./Submit.svelte";
  import Switch from "./Switch.svelte";

  // Tells someone through a webhook that this server crashed. Off until an
  // address has been entered and has answered.
  let { id }: { id: string } = $props();

  let host = $state<string | null>(null); // where messages go; "" for nowhere
  let on = $state(false);
  let url = $state("");
  let error = $state("");
  let busy = $state(false);

  onMount(async () => {
    try {
      host = (await api<{ host: string }>("GET", `/servers/${id}/alert`)).host;
      on = !!host;
    } catch (e) {
      error = explain(e);
    }
  });

  async function put(to: string) {
    busy = true;
    error = "";
    try {
      await api("PUT", `/servers/${id}/alert`, { url: to, lang: lang.value });
      host = to ? new URL(to).hostname : "";
      url = "";
      notify(t(to ? "alert.on" : "alert.off"));
    } catch (e) {
      error = explain(e);
      on = true;
    }
    busy = false;
  }
</script>

<section class="stack">
  <div>
    <h2>{t("alert.title")}</h2>
    <p class="soft">{t("alert.lead")}</p>
  </div>
  {#if host !== null}
    <Switch bind:checked={on} onchange={(v) => !v && host && put("")}>{t("alert.switch")}{#if host}<br /><span class="soft small">{t("alert.to", { host })}</span>{/if}</Switch>
    {#if on && !host}
      <form
        onsubmit={(e) => {
          e.preventDefault();
          put(url.trim());
        }}
      >
        <Field id="alert-url" label={t("alert.url")} hint={t("alert.url_hint")}>
          <input id="alert-url" type="url" bind:value={url} required maxlength="1000" pattern="https://.*" placeholder="https://discord.com/api/webhooks/…" autocomplete="off" autocapitalize="none" spellcheck="false" />
        </Field>
        {#if error}<p class="error" role="alert">{error}</p>{/if}
        <Submit {busy} failed={!!error}>{t("alert.save")}</Submit>
      </form>
    {/if}
  {/if}
  {#if error && (host === null || host)}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  section {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
</style>
