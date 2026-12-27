<script lang="ts">
  import { api, explain, kindName, type Version } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import Choices from "./Choices.svelte";
  import Field from "./Field.svelte";
  import Select from "./Select.svelte";

  // Leaves version empty while a list is loading.
  // only narrows the types down, for servers that cannot become just anything.
  let { kind = $bindable("paper"), version = $bindable(""), only = () => true }: { kind: string; version: string; only?: (kind: string) => boolean } = $props();

  const about = { paper: "kind.paper_about", purpur: "kind.purpur_about", vanilla: "kind.vanilla_about", fabric: "kind.fabric_about", forge: "kind.forge_about", neoforge: "kind.neoforge_about", bedrock: "kind.bedrock_about", velocity: "kind.velocity_about" } as const;
  const kinds = $derived((Object.keys(about) as (keyof typeof about)[]).filter(only).map((k) => ({ value: k as string, label: kindName(k), about: t(about[k]) })));
  let versions = $state.raw<Version[]>([]);
  let error = $state("");
  let attempt = $state(0);

  $effect(() => {
    const wanted = kind;
    void attempt;
    let stale = false;
    versions = [];
    error = "";
    api<Version[]>("GET", `/software/${wanted}/versions`)
      .then((v) => {
        if (stale) return;
        versions = v;
        // Keep the chosen version if this type has it too.
        if (!v.some((x) => x.id === version)) version = (v.find((x) => x.stable) ?? v[0])?.id ?? "";
      })
      .catch((e) => stale || (error = explain(e)));
    return () => (stale = true);
  });

  const beta = $derived(versions.find((v) => v.id === version)?.stable === false);
</script>

<Choices label={t("new.kind")} bind:value={kind} options={kinds} />

{#if error}
  <div class="field">
    <span class="label">{t(kind === "velocity" ? "new.version_own" : "new.version")}</span>
    <p class="error" role="alert">{error}</p>
    <button type="button" class="link" onclick={() => attempt++}>{t("reason.retry")}</button>
  </div>
{:else}
  <Field id="version" label={t(kind === "velocity" ? "new.version_own" : "new.version")} hint={kind === "velocity" ? t("new.version_proxy") : t(beta ? "new.version_beta_hint" : "new.version_hint")} warn={beta}>
    <Select id="version" bind:value={version} disabled={!versions.length} placeholder={t("app.loading")} options={versions.map((v) => ({ value: v.id, label: v.stable ? v.id : t("new.version_beta", { id: v.id }) }))} />
  </Field>
{/if}

<style>
  .link {
    justify-self: start;
  }
</style>
