<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { has, t, type Key } from "../lib/i18n.svelte";
  import { quietly } from "../lib/loading";
  import Submit from "../ui/Submit.svelte";
  import Check from "../ui/Check.svelte";
  import Field from "../ui/Field.svelte";

  interface Status {
    domain: string;
    state: "off" | "working" | "on" | "failed";
    error?: string;
    detail?: string;
  }
  let status = $state.raw<Status | null>(null);
  let editing = $state(false);
  let domain = $state("");
  let agree = $state(false);
  let error = $state("");
  let busy = $state(false);

  const load = async () => (status = await api<Status>("GET", "/https").catch(() => status));
  onMount(() => {
    load();
    const timer = setInterval(() => status?.state === "working" && quietly(load), 1500);
    return () => clearInterval(timer);
  });

  async function send(name: string) {
    error = "";
    busy = true;
    try {
      await api("PUT", "/https", { domain: name, agree: true });
      editing = false;
      status = { domain: name, state: name ? "working" : "off" };
      setTimeout(() => quietly(load), 1000);
    } catch (e) {
      error = explain(e);
      if (!editing) notify(error, true);
    }
    busy = false;
  }

  async function off() {
    if ((await ask({ title: t("domain.off_title"), body: t("domain.off_body"), action: t("domain.off"), danger: true })) !== null) await send("");
  }

  const why = $derived(status?.error && has("domain." + status.error) ? t(("domain." + status.error) as Key) : t("domain.other"));
</script>

<section class="stack">
  <div>
    <h2>{t("domain.title")}</h2>
    <p class="soft">{t("domain.lead")}</p>
  </div>
  {#if status?.state === "off" || editing}
    <form
      class="narrow"
      onsubmit={(e) => {
        e.preventDefault();
        send(domain.trim());
      }}
    >
      <ul>
        <li>{t("domain.need_dns")}</li>
        <li>{t("domain.need_ports")}</li>
      </ul>
      <Field id="domain" label={t("domain.name")}>
        <input id="domain" bind:value={domain} required placeholder="panel.example.com" autocapitalize="none" spellcheck="false" />
      </Field>
      <Check bind:checked={agree} required>{t("domain.agree_before")} <a href="https://letsencrypt.org/repository/" target="_blank" rel="noreferrer">{t("domain.agree_link")}</a>.</Check>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("domain.save")}</Submit>
        {#if editing}<button class="button" type="button" onclick={() => (editing = false)}>{t("app.cancel")}</button>{/if}
      </div>
    </form>
  {:else if status}
    {#if status.state === "working"}
      <p role="status" class="note">{t("domain.working", { domain: status.domain })}</p>
    {:else if status.state === "on"}
      <p>{t("domain.on")} <a href="https://{status.domain}">https://{status.domain}</a></p>
    {:else}
      <div class="note bad" role="alert">
        <p><strong>{t("domain.failed", { domain: status.domain })}</strong></p>
        <p>{why}</p>
        {#if status.detail && !["port_80", "port_443"].includes(status.error ?? "")}<p class="small mono detail">{status.detail}</p>{/if}
      </div>
    {/if}
    <div class="row">
      {#if status.state === "failed"}<button class="button main" onclick={() => send(status!.domain)}>{t("domain.retry")}</button>{/if}
      <button class="button" onclick={() => ((editing = true), (domain = status!.domain), (agree = false), (error = ""))}>{t("domain.change")}</button>
      <button class="button" onclick={off}>{t("domain.off")}</button>
    </div>
  {/if}
</section>

<style>
  section {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
  ul {
    margin: 0;
    padding-left: 1.2rem;
  }
  .detail {
    margin-top: 0.4rem;
    overflow-wrap: anywhere;
  }
</style>
