<script lang="ts" module>
  // What the machine found in an archive.
  export interface Found {
    id: string;
    kind: string;
    version: string;
    loader: string;
    name: string;
    port: number;
    size: number;
  }
</script>

<script lang="ts">
  import { onDestroy } from "svelte";
  import { api, explain, kindName } from "../lib/api";
  import { bytes, t } from "../lib/i18n.svelte";
  import { upload } from "../lib/uploads.svelte";
  import Icon from "./Icon.svelte";
  import Progress from "./Progress.svelte";

  // Sends the archive of a server from elsewhere to a machine, which looks into
  // it. used says that a server was made from it, so it is no longer ours.
  let { machine, found = $bindable(null), used }: { machine: string; found: Found | null; used: boolean } = $props();

  let input: HTMLInputElement;
  let file = $state.raw<File | null>(null);
  let sent = $state(0);
  let request: XMLHttpRequest | undefined;
  let error = $state("");
  let over = $state(false);
  let waiting: { id: string; machine: string } | null = null;

  function drop() {
    request?.abort();
    request = undefined;
    if (waiting && !used) api("DELETE", `/uploads/${waiting.id}?${new URLSearchParams({ node: waiting.machine })}`).catch(() => {});
    waiting = file = found = null;
  }
  onDestroy(drop);

  async function send(f?: File) {
    if (!f) return;
    drop();
    error = "";
    sent = 0;
    file = f;
    const to = machine;
    const mine = (request = new XMLHttpRequest());
    try {
      const got = await upload<Found>(mine, "POST", `/uploads?${new URLSearchParams({ node: to })}`, f, (n) => (sent = n));
      if (request !== mine) return;
      waiting = { id: got.id, machine: to };
      found = got;
    } catch (e) {
      if (request !== mine) return; // cancelled
      file = null;
      error = explain(e);
    }
  }

  const what = $derived(found ? [kindName(found.kind), found.version, found.loader && t("stat.loader", { id: found.loader })].filter(Boolean).join(", ").replace(", ", " ") : "");
</script>

<div
  class={["box", { over }]}
  role="group"
  aria-label={t("new.import")}
  ondragover={(e) => (e.preventDefault(), (over = true))}
  ondragleave={() => (over = false)}
  ondrop={(e) => (e.preventDefault(), (over = false), send(e.dataTransfer?.files[0]))}
>
  {#if !file}
    <button class="button" type="button" onclick={() => input.click()}>{t("import.choose")}</button>
    <p class="hint">{t("import.hint")}</p>
  {:else if !found}
    <div class="line">
      <div class="grow">
        <!-- All sent, but the machine is still reading. -->
        <Progress value={sent < file.size ? { done: sent, total: file.size } : { done: 0, total: 0 }} label={sent < file.size ? t("import.sending", { name: file.name }) : t("import.looking")} />
      </div>
      <button class="button small-button" type="button" onclick={drop}>{t("app.cancel")}</button>
    </div>
  {:else}
    <div class="line" role="status">
      <div class="grow">
        <p><strong>{found.kind ? t("import.found", { what }) : file.name}</strong></p>
        <p class="small soft">{file.name}, {bytes(found.size)}</p>
      </div>
      <button class="icon" type="button" aria-label={t("app.cancel")} onclick={drop}><Icon name="close" /></button>
    </div>
    <p class={["small", { unsure: !found.kind }]}>{t(found.kind ? "import.check" : "import.unsure")}</p>
  {/if}
  <input bind:this={input} type="file" accept=".zip,.tar,.gz,.tgz,.xz,.txz" hidden onchange={(e) => (send(e.currentTarget.files?.[0]), (e.currentTarget.value = ""))} />
</div>
{#if error}<p class="error" role="alert">{error}</p>{/if}

<style>
  .box {
    display: grid;
    gap: 0.6rem;
    padding: 1rem 1.25rem;
    background: var(--raised);
    border: 2px solid transparent;
  }
  .over {
    border-color: var(--ink);
  }
  .box > .button {
    justify-self: start;
    background: var(--bg);
  }
  .line {
    display: flex;
    align-items: center;
    gap: 1rem;
  }
  .grow {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .unsure {
    color: var(--busy);
  }
</style>
