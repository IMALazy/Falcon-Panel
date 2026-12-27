<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import Field from "./Field.svelte";
  import Check from "./Check.svelte";
  import Submit from "./Submit.svelte";
  import Switch from "./Switch.svelte";

  // Tells someone through a webhook what happens to this server. Off until an
  // address has been entered and has answered.
  let { id }: { id: string } = $props();

  let host = $state<string | null>(null); // where messages go; "" for nowhere
  let on = $state(false);
  let url = $state("");
  let error = $state("");
  let busy = $state(false);
  const kinds = ["crash", "state", "schedule"] as const;
  let events = $state<string[]>([]);
  let saved = $state("");

  onMount(async () => {
    try {
      const a = await api<{ host: string; events: string[] }>("GET", `/servers/${id}/alert`);
      host = a.host;
      events = a.events;
      saved = events.toSorted().join();
      on = !!host;
    } catch (e) {
      error = explain(e);
    }
  });

  // An empty address with events keeps the one there is.
  async function put(to: string, what: string[] = events) {
    busy = true;
    error = "";
    try {
      await api("PUT", `/servers/${id}/alert`, { url: to, lang: lang.value, events: what });
      if (to || !what.length) host = to ? new URL(to).hostname : "";
      saved = events.toSorted().join();
      url = "";
      notify(t(what.length ? "alert.on" : "alert.off"));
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
    <Switch bind:checked={on} onchange={(v) => !v && host && put("", [])}>{t("alert.switch")}{#if host}<br /><span class="soft small">{t("alert.to", { host })}</span>{/if}</Switch>
    {#if on}
      <fieldset>
        <legend>{t("alert.about")}</legend>
        {#each kinds as k (k)}
          <Check checked={events.includes(k)} onchange={(v) => (events = v ? [...events, k] : events.filter((x) => x !== k))}>{t(`alert.${k}`)}<br /><span class="soft small">{t(`alert.${k}_hint`)}</span></Check>
        {/each}
      </fieldset>
    {/if}
    {#if on && host && events.length && events.toSorted().join() !== saved}
      <Submit type="button" {busy} failed={!!error} onclick={() => put("")}>{t("alert.save")}</Submit>
    {/if}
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
        <Submit {busy} failed={!!error} disabled={!events.length}>{t("alert.save")}</Submit>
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
  section > :global(.button) {
    justify-self: start;
  }
  fieldset {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
    font-weight: 650;
  }
</style>
