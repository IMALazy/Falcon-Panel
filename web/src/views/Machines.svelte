<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { row, shift } from "../lib/motion";
  import { api, explain, type Machine } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";
  import { quietly } from "../lib/loading";
  import Submit from "../ui/Submit.svelte";
  import Domain from "./Domain.svelte";
  import DatabaseHosts from "./DatabaseHosts.svelte";
  import Storage from "./Storage.svelte";
  import Copy from "../ui/Copy.svelte";
  import Field from "../ui/Field.svelte";
  import Loading from "../ui/Loading.svelte";

  let list = $state.raw<Machine[] | null>(null);
  let error = $state("");
  let adding = $state(false);
  let name = $state("");
  let formError = $state("");
  let busy = $state(false);
  let join = $state.raw<{ name: string; commands: { label: string; text: string }[]; known: string[] } | null>(null);
  let editing = $state<{ id: string; name: string; address: string } | null>(null);

  async function load() {
    try {
      list = await api<Machine[]>("GET", "/nodes");
      error = "";
      const fresh = join && list.find((n) => !join!.known.includes(n.id));
      if (fresh) {
        notify(t("node.joined", { name: fresh.name }));
        join = null;
      }
    } catch (e) {
      error = explain(e);
    }
  }
  onMount(() => {
    load();
    const timer = setInterval(() => document.hidden || quietly(load), 4000);
    return () => clearInterval(timer);
  });

  async function add(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      const r = await api<{ code: string; release: string }>("POST", "/nodes/join", { name });
      const commands = r.release
        ? [
            { label: t("node.join_linux"), text: `curl -fsSL ${r.release}/install.sh | sudo sh -s -- --join ${r.code}` },
            { label: t("node.join_windows"), text: `& ([scriptblock]::Create((irm ${r.release}/install.ps1))) -Join ${r.code}` },
          ]
        : [{ label: t("node.join_manual"), text: `./falcon install --join ${r.code}` }];
      join = { name, commands, known: (list ?? []).map((n) => n.id) };
      adding = false;
      name = formError = "";
    } catch (e) {
      formError = explain(e);
    }
    busy = false;
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!editing) return;
    busy = true;
    try {
      await api("PATCH", `/nodes/${editing.id}`, { name: editing.name, address: editing.address });
      editing = null;
      notify(t("app.saved"));
      await load();
    } catch (e) {
      formError = explain(e);
    }
    busy = false;
  }

  async function remove(n: Machine) {
    if ((await ask({ title: t("node.remove_title", { name: n.name }), body: t("node.remove_body", { n: n.servers }), action: t("node.remove"), danger: true })) === null) return;
    try {
      await api("DELETE", `/nodes/${n.id}`);
      notify(t("node.removed", { name: n.name }));
    } catch (e) {
      notify(explain(e), true);
    }
    await load();
  }
</script>

<div class="page stack">
  <div class="top">
    <h1>{t("app.machines")}</h1>
    {#if !adding && !join}<button class="button main" onclick={() => (adding = true)}>{t("node.add")}</button>{/if}
  </div>
  <p class="soft">{t("node.lead")}</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if adding}
    <form class="narrow" onsubmit={add}>
      <h2>{t("node.add")}</h2>
      <Field id="n-name" label={t("node.name")} hint={t("node.name_hint")}>
        <input id="n-name" bind:value={name} required maxlength="50" />
      </Field>
      {#if formError}<p class="error" role="alert">{formError}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("node.make")}</Submit>
        <button class="button" type="button" onclick={() => (adding = false)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else if join}
    <section class="note join">
      <h2>{t("node.join_title", { name: join.name })}</h2>
      {#each join.commands as c (c.label)}
        <p>{c.label}</p>
        <pre class="mono">{c.text}</pre>
        <Copy text={c.text} class="button small-button" />
      {/each}
      <p class="small">{t("node.join_3")}</p>
      <div class="row">
        <button class="button" onclick={() => (join = null)}>{t("app.close")}</button>
        <span role="status">{t("node.wait")}</span>
      </div>
    </section>
  {/if}

  {#if list}
    <ul class="rows">
      {#each list as n (n.id)}
        <li transition:row animate:flip={shift}>
          {#if editing?.id === n.id}
            <form class="narrow edit" onsubmit={save}>
              <Field id="e-name" label={t("node.name")}>
                <input id="e-name" bind:value={editing.name} required maxlength="50" />
              </Field>
              <Field id="e-address" label={t("node.address")} hint={t("node.address_hint")}>
                <input id="e-address" bind:value={editing.address} autocapitalize="none" spellcheck="false" />
              </Field>
              {#if formError}<p class="error" role="alert">{formError}</p>{/if}
              <div class="row">
                <Submit {busy}>{t("app.save")}</Submit>
                <button class="button" type="button" onclick={() => (editing = null)}>{t("app.cancel")}</button>
              </div>
            </form>
          {:else}
            <div>
              <strong>{n.name}</strong>
              <p class={n.online ? "on" : "soft"}>{t(n.online ? "node.online" : "node.offline")}{#if n.local}, {t("node.here").toLowerCase()}{/if}</p>
              <p class="small soft num">
                {t("node.servers", { n: n.servers })}{#if n.info}, {t("list.machine_mem", { used: bytes(n.info.mem_used), total: bytes(n.info.mem_total) })}, {t("list.machine_disk", { free: bytes(n.info.disk_free), total: bytes(n.info.disk_total) })}{:else if n.last_seen}, {t("node.seen", { time: when(n.last_seen) })}{/if}
              </p>
              {#if n.address}<p class="small soft">{n.address}</p>{/if}
              {#if !n.local && n.online && n.version !== list.find((x) => x.local)?.version}<p class="small">{t("node.old")}</p>{/if}
            </div>
            <div class="row">
              <button class="button small-button" onclick={() => ((editing = { id: n.id, name: n.name, address: n.address }), (formError = ""))}>{t("node.edit")}</button>
              {#if !n.local}<button class="button small-button danger" onclick={() => remove(n)}>{t("node.remove")}</button>{/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {:else if !error}
    <Loading />
  {/if}

  <Domain />
  <DatabaseHosts />
  <Storage />
</div>

<style>
  .on {
    color: var(--run);
    font-weight: 600;
  }
  .edit {
    flex: 1;
  }
  .join {
    display: grid;
    gap: 0.9rem;
  }
  .join > :global(.button) {
    justify-self: start;
  }
  pre {
    margin: 0;
    padding: 0.9rem 1rem;
    background: var(--log);
    color: #efefec;
    border-radius: 6px;
    font-size: 0.8125rem;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
