<script lang="ts">
  import { onMount } from "svelte";
  import { api, explain, type DatabaseHost } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";

  let list = $state.raw<DatabaseHost[] | null>(null);
  let form = $state<{ id: number; name: string; address: string; public_address: string; username: string; password: string } | null>(null);
  let error = $state("");
  let busy = $state(false);

  const load = async () => (list = await api<DatabaseHost[]>("GET", "/dbhosts").catch(() => list));
  onMount(load);

  function edit(h?: DatabaseHost) {
    error = "";
    form = h
      ? { id: h.id, name: h.name, address: h.address ?? "", public_address: h.public_address === h.address ? "" : h.public_address, username: h.username ?? "", password: "" }
      : { id: 0, name: "MySQL", address: "127.0.0.1:3306", public_address: "", username: "root", password: "" };
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form) return;
    busy = true;
    error = "";
    const { id, ...body } = form;
    try {
      await api(id ? "PUT" : "POST", id ? `/dbhosts/${id}` : "/dbhosts", body);
      notify(t("dbhost.saved", { name: form.name }));
      form = null;
      await load();
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }

  async function remove(h: DatabaseHost) {
    if ((await ask({ title: t("dbhost.remove_title", { name: h.name }), action: t("dbhost.remove"), danger: true })) === null) return;
    try {
      await api("DELETE", `/dbhosts/${h.id}`);
    } catch (e) {
      notify(explain(e), true);
    }
    await load();
  }
</script>

<section class="stack">
  <div>
    <h2>{t("dbhost.title")}</h2>
    <p class="soft">{t("dbhost.lead")}</p>
  </div>
  {#if form}
    <form class="narrow" onsubmit={save}>
      <div class="field">
        <label for="h-name">{t("sched.name")}</label>
        <input id="h-name" bind:value={form.name} required maxlength="50" />
      </div>
      <div class="field">
        <label for="h-address">{t("dbhost.address")}</label>
        <input id="h-address" bind:value={form.address} required autocapitalize="none" spellcheck="false" />
        <p class="hint">{t("dbhost.address_hint")}</p>
      </div>
      <div class="field">
        <label for="h-public">{t("dbhost.public")}</label>
        <input id="h-public" bind:value={form.public_address} autocapitalize="none" spellcheck="false" />
        <p class="hint">{t("dbhost.public_hint")}</p>
      </div>
      <div class="field">
        <label for="h-user">{t("field.username")}</label>
        <input id="h-user" bind:value={form.username} required autocomplete="off" autocapitalize="none" spellcheck="false" />
        <p class="hint">{t("dbhost.user_hint")}</p>
      </div>
      <div class="field">
        <label for="h-pass">{t("field.password")}</label>
        <input id="h-pass" type="password" bind:value={form.password} autocomplete="new-password" />
        {#if form.id}<p class="hint">{t("dbhost.password_keep")}</p>{/if}
      </div>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <button class="button main" disabled={busy}>{t("dbhost.save")}</button>
        <button class="button" type="button" onclick={() => (form = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else}
    {#if list?.length}
      <ul class="rows">
        {#each list as h (h.id)}
          <li>
            <div>
              <strong>{h.name}</strong>
              <p class="small soft">{h.username}, {h.address}</p>
            </div>
            <div class="row">
              <button class="button small-button" onclick={() => edit(h)}>{t("node.edit")}</button>
              <button class="button small-button danger" onclick={() => remove(h)}>{t("dbhost.remove")}</button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    <button class="button" onclick={() => edit()}>{t("dbhost.add")}</button>
  {/if}
</section>

<style>
  section {
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
  section > .button {
    justify-self: start;
  }
</style>
