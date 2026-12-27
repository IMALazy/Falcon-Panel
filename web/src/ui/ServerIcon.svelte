<script lang="ts">
  import { api, explain, type Server, type Status } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { shrink } from "../lib/shrink";
  import Submit from "./Submit.svelte";

  // The picture that players see in their server list.
  let { server, status }: { server: Server; status: Status | null } = $props();
  let input: HTMLInputElement;
  let busy = $state(false);

  async function put(file?: File) {
    if (!file) return;
    busy = true;
    try {
      const small = await shrink(file).catch(() => null);
      if (!small) notify(t("err.bad_icon"), true);
      else {
        const res = await fetch(`/api/servers/${server.id}/icon`, { method: "PUT", body: small });
        if (!res.ok) throw new Error();
        notify(t("icon.saved"));
      }
    } catch {
      notify(t("icon.failed"), true);
    }
    busy = false;
  }
</script>

<div class="field">
  <span class="label">{t("icon.title")}</span>
  <div class="row">
    {#if status?.icon}
      <img src="/api/servers/{server.id}/icon?v={status.icon}" alt={t("icon.now")} width="64" height="64" />
    {:else}
      <span class="none" aria-hidden="true"></span>
    {/if}
    <Submit type="button" class="small-button" {busy} onclick={() => input.click()}>{t(status?.icon ? "icon.change" : "icon.add")}</Submit>
    {#if status?.icon}<button class="button small-button" type="button" onclick={() => api("DELETE", `/servers/${server.id}/icon`).catch((e) => notify(explain(e), true))}>{t("icon.remove")}</button>{/if}
    <input bind:this={input} type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden onchange={(e) => (put(e.currentTarget.files?.[0]), (e.currentTarget.value = ""))} />
  </div>
  <p class="hint">{t("icon.hint")}</p>
</div>

<style>
  img,
  .none {
    width: 64px;
    height: 64px;
    border-radius: 6px;
    image-rendering: pixelated;
  }
  .none {
    background: linear-gradient(105deg, var(--line) 45%, var(--raised) calc(45% + 1px));
  }
</style>
