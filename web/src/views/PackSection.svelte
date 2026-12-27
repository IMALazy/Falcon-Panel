<script lang="ts">
  import { api, explain, type Server, type Status } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { withPack } from "../lib/pack";
  import type { Project } from "../ui/Finder.svelte";
  import Submit from "../ui/Submit.svelte";
  import PackPicker from "../ui/PackPicker.svelte";

  let { server, status, idle, onclose }: { server: Server; status: Status | null; idle: boolean; onclose: () => void } = $props();
  let open = $state(false);
  let project = $state<Project | null>(null);
  let file = $state("");
  let busy = $state(false);

  async function install() {
    if (!project) return;
    busy = true;
    const p = project;
    try {
      const done = await withPack(async (skip) => {
        await api("POST", `/servers/${server.id}/pack`, { provider: p.provider, project: p.id, file, skip_missing: skip });
        return true;
      });
      if (done) {
        notify(t("pack.started"));
        open = false;
        project = null;
        onclose();
      }
    } catch (e) {
      notify(explain(e), true);
    }
    busy = false;
  }
</script>

<section class="stack">
  <div>
    <h2>{t("pack.section")}</h2>
    {#if status?.pack}<p class="soft">{t("pack.now", { name: status.pack.name, version: status.pack.version })}</p>{/if}
  </div>
  <p>{t("pack.lead")}</p>
  {#if !idle}
    <p>{t("settings.version_offline")}</p>
  {:else if open}
    <PackPicker bind:project bind:file />
    {#if project}<Submit type="button" class="" {busy} wait={t("new.pack_busy")} disabled={!file} onclick={install}>{t("pack.install")}</Submit>{/if}
  {:else}
    <button class="button" onclick={() => (open = true)}>{t("pack.open")}</button>
  {/if}
</section>

<style>
  section {
    gap: 1.2rem;
    padding-top: 1.75rem;
    border-top: 1px solid var(--line);
  }
  section > :global(.button) {
    justify-self: start;
  }
</style>
