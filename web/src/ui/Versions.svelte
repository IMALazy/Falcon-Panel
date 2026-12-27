<script lang="ts" module>
  export interface FileVersion {
    id: string;
    name: string;
    channel: string;
    versions: string[];
  }
</script>

<script lang="ts">
  import { api, explain } from "../lib/api";
  import { t } from "../lib/i18n.svelte";

  // path lists the versions of one project; value is the chosen one.
  let { path, value = $bindable(""), showGame = false }: { path: string; value: string; showGame?: boolean } = $props();
  let list = $state.raw<FileVersion[] | null>(null);
  let error = $state("");

  $effect(() => {
    let stale = false;
    list = null;
    api<FileVersion[]>("GET", path)
      .then((v) => {
        if (stale) return;
        list = v;
        value = (v.find((x) => x.channel === "release") ?? v[0])?.id ?? "";
      })
      .catch((e) => stale || (error = explain(e)));
    return () => (stale = true);
  });

  function text(v: FileVersion): string {
    const name = v.channel === "beta" ? t("addon.channel_beta", { name: v.name }) : v.channel === "alpha" ? t("addon.channel_alpha", { name: v.name }) : v.name;
    return showGame && v.versions?.length ? `${name}, Minecraft ${v.versions.at(-1)}` : name;
  }
</script>

{#if error}
  <p class="error" role="alert">{error}</p>
{:else}
  <select aria-label={t("addon.version")} bind:value disabled={!list?.length}>
    {#each list ?? [] as v (v.id)}<option value={v.id}>{text(v)}</option>{:else}<option value="">{list ? t("err.no_fitting_version") : t("app.loading")}</option>{/each}
  </select>
{/if}
