<script lang="ts">
  import { flip } from "svelte/animate";
  import { slide } from "svelte/transition";
  import { api, ApiError, explain, type Account } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { t, when } from "../lib/i18n.svelte";
  import { row, shift, unfold } from "../lib/motion";
  import Copy from "./Copy.svelte";
  import Field from "./Field.svelte";
  import Password from "./Password.svelte";
  import Segments from "./Segments.svelte";
  import Submit from "./Submit.svelte";
  import Switch from "./Switch.svelte";

  // Keys let programs do what this person may do, without the password.
  let { account, reload }: { account: Account; reload: () => Promise<void> } = $props();

  const DOCS = "https://github.com/IMALazy/Falcon-Panel/blob/main/docs/api.md";
  let form = $state<{ name: string; read_only: boolean; days: string; password: string } | null>(null);
  let made = $state("");
  let error = $state("");
  let wrong = $state(false);
  let busy = $state(false);

  async function create(e: SubmitEvent) {
    e.preventDefault();
    if (!form) return;
    busy = true;
    error = "";
    wrong = false;
    try {
      made = (await api<{ key: string }>("POST", "/account/keys", { ...form, days: Number(form.days) })).key;
      form = null;
      await reload();
    } catch (e) {
      error = explain(e);
      wrong = e instanceof ApiError && e.code === "wrong_password";
    }
    busy = false;
  }

  async function remove(k: Account["keys"][number]) {
    if ((await ask({ title: t("key.remove_title", { name: k.name }), body: t("key.remove_body"), action: t("app.delete"), danger: true })) === null) return;
    await api("DELETE", `/account/keys/${k.id}`).catch((e) => notify(explain(e), true));
    await reload();
  }
</script>

<section class="stack">
  <div>
    <h2>{t("key.title")}</h2>
    <p class="soft">{t("key.lead")} <a href={DOCS} target="_blank" rel="noreferrer">{t("key.docs")}</a></p>
  </div>
  {#if made}
    <div class="note stack" role="status">
      <p>{t("key.once")}</p>
      <p class="secret mono">{made} <Copy picture text={made} /></p>
      <div class="row"><button class="button small-button" type="button" onclick={() => (made = "")}>{t("key.kept")}</button></div>
    </div>
  {/if}
  {#if account.keys.length}
    <ul class="rows">
      {#each account.keys as k (k.id)}
        <li transition:row animate:flip={shift}>
          <div>
            <strong>{k.name}</strong>
            <p class="small soft num">
              {t(k.read_only ? "key.reads" : "key.all")}, {k.used_at ? t("key.used", { time: when(k.used_at) }) : t("key.unused")}{#if k.expires_at}, {t(k.expires_at < Date.now() ? "key.expired" : "key.until", { time: when(k.expires_at) })}{/if}
            </p>
          </div>
          <button class="button small-button danger" type="button" onclick={() => remove(k)}>{t("app.delete")}</button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if form}
    <form onsubmit={create} transition:slide={unfold()}>
      <Field id="key-name" label={t("key.name")} hint={t("key.name_hint")}>
        <input id="key-name" bind:value={form.name} required maxlength="50" autocomplete="off" />
      </Field>
      <Switch bind:checked={form.read_only}>{t("key.read_only")}<br /><span class="soft small">{t("key.read_only_hint")}</span></Switch>
      <div class="field">
        <span class="label">{t("key.expires")}</span>
        <Segments
          label={t("key.expires")}
          bind:value={form.days}
          options={[
            { value: "30", label: t("key.days", { n: 30 }) },
            { value: "90", label: t("key.days", { n: 90 }) },
            { value: "365", label: t("key.year") },
            { value: "0", label: t("key.never") },
          ]}
        />
      </div>
      <Field id="key-pass" label={t("account.old")} refused={wrong}>
        <Password id="key-pass" bind:value={form.password} required autocomplete="current-password" />
      </Field>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("key.create")}</Submit>
        <button class="button" type="button" onclick={() => (form = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else}
    <button class="button" type="button" onclick={() => ((form = { name: "", read_only: true, days: "90", password: "" }), (error = ""))}>{t("key.create")}</button>
  {/if}
</section>

<style>
  section > .button {
    justify-self: start;
  }
  li p::first-letter {
    text-transform: uppercase;
  }
  .secret {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    overflow-wrap: anywhere;
  }
</style>
