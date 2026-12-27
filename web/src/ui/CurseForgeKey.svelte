<script lang="ts">
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Submit from "./Submit.svelte";
  import Field from "./Field.svelte";
  import Password from "./Password.svelte";

  let { onsaved }: { onsaved: () => void } = $props();
  let key = $state("");
  let error = $state("");
  let busy = $state(false);

  async function save(e: SubmitEvent) {
    // This form can sit inside a page that has a form of its own.
    e.preventDefault();
    e.stopPropagation();
    busy = true;
    error = "";
    try {
      await api("PUT", "/curseforge", { key });
      key = "";
      notify(t("cf.saved"));
      onsaved();
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<form class="narrow" onsubmit={save}>
  <div>
    <h2>{t("cf.title")}</h2>
    <p class="soft">{t("cf.lead")}</p>
  </div>
  <ol>
    <li>{t("cf.step1")} <a href="https://console.curseforge.com" target="_blank" rel="noreferrer">console.curseforge.com</a> {t("cf.step1_after")}</li>
    <li>{t("cf.step2")}</li>
    <li>{t("cf.step3")}</li>
  </ol>
  <Field id="cf-key" label={t("cf.key")}>
    <Password id="cf-key" bind:value={key} required autocomplete="off" />
  </Field>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <Submit {busy}>{t("cf.save")}</Submit>
</form>

<style>
  ol {
    margin: 0;
    padding-left: 1.3rem;
  }
</style>
