<script lang="ts">
  import { api, explain, kindName, type Loader, type Version } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import Choices from "./Choices.svelte";
  import Field from "./Field.svelte";
  import Select from "./Select.svelte";

  // Leaves version empty while a list is loading.
  // only narrows the types down, for servers that cannot become just anything.
  let { kind = $bindable("paper"), version = $bindable(""), loader = $bindable(""), only = () => true }: { kind: string; version: string; loader?: string; only?: (kind: string) => boolean } = $props();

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
      .then((v) => stale || (versions = v))
      .catch((e) => stale || (error = explain(e)));
    return () => (stale = true);
  });

  // Keep the chosen version if this type has it too.
  $effect(() => {
    if (versions.length && !versions.some((x) => x.id === version)) version = (versions.find((x) => x.stable) ?? versions[0]).id;
  });

  // Mod loaders have versions of their own. Leaving loader empty takes the
  // recommended one, also when the server is installed again later.
  let loaders = $state.raw<Loader[]>([]);
  const modded = $derived(["fabric", "forge", "neoforge"].includes(kind));
  $effect(() => {
    loaders = [];
    if (!modded || !versions.some((x) => x.id === version)) return;
    let stale = false;
    api<Loader[]>("GET", `/software/${kind}/versions/${version}/loaders`)
      .then((v) => stale || (loaders = v))
      .catch((e) => stale || (error = explain(e)));
    return () => (stale = true);
  });
  $effect(() => {
    if (!modded || (loaders.length && !loaders.some((x) => x.id === loader))) loader = "";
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
  {#if modded}
    <Field id="loader" label={t("new.loader", { kind: kindName(kind) })} hint={t("new.loader_hint")}>
      <Select id="loader" bind:value={loader} disabled={!loaders.length} placeholder={t("app.loading")} options={loaders.length ? [{ value: "", label: t("new.loader_auto", { id: loaders.find((l) => l.recommended)?.id ?? loaders[0].id }) }, ...loaders.map((l) => ({ value: l.id, label: l.id }))] : []} />
    </Field>
  {/if}
{/if}

<style>
  .link {
    justify-self: start;
  }
</style>
