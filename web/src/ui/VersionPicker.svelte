<script lang="ts">
  import { api, explain, kindName, type Version } from "../lib/api";
  import { t } from "../lib/i18n.svelte";

  // Leaves version empty while a list is loading.
  // only narrows the types down, for servers that cannot become just anything.
  let { kind = $bindable("paper"), version = $bindable(""), only = () => true }: { kind: string; version: string; only?: (kind: string) => boolean } = $props();

  const about = { paper: "kind.paper_about", purpur: "kind.purpur_about", vanilla: "kind.vanilla_about", fabric: "kind.fabric_about", forge: "kind.forge_about", neoforge: "kind.neoforge_about", bedrock: "kind.bedrock_about" } as const;
  const kinds = $derived((Object.keys(about) as (keyof typeof about)[]).filter(only));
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

<fieldset>
  <legend class="label">{t("new.kind")}</legend>
  {#each kinds as k (k)}
    <label>
      <input type="radio" name="kind" value={k} bind:group={kind} />
      <span><strong>{kindName(k)}</strong><br /><span class="soft small">{t(about[k])}</span></span>
    </label>
  {/each}
</fieldset>

<div class="field">
  <label for="version">{t("new.version")}</label>
  {#if error}
    <p class="error" role="alert">{error}</p>
    <button type="button" class="link" onclick={() => attempt++}>{t("reason.retry")}</button>
  {:else}
    <select id="version" bind:value={version} disabled={!versions.length} aria-describedby="version-hint">
      {#each versions as v (v.id)}
        <option value={v.id}>{v.stable ? v.id : t("new.version_beta", { id: v.id })}</option>
      {:else}
        <option value={version}>{t("app.loading")}</option>
      {/each}
    </select>
    <p class={["hint", { warn: beta }]} id="version-hint">{t(beta ? "new.version_beta_hint" : "new.version_hint")}</p>
  {/if}
</div>

<style>
  fieldset {
    display: grid;
    gap: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 0.35rem;
  }
  label:has(input[type="radio"]) {
    display: flex;
    gap: 0.8rem;
    padding: 0.8rem 1rem;
    border: 1px solid var(--field);
    margin-top: -1px;
    cursor: pointer;
  }
  label:first-of-type {
    border-radius: 6px 6px 0 0;
  }
  label:last-of-type {
    border-radius: 0 0 6px 6px;
  }
  label:has(:checked) {
    background: var(--raised);
    box-shadow: inset 5px 0 var(--ink);
  }
  input[type="radio"] {
    flex: none;
    width: 18px;
    height: 18px;
    margin: 3px 0 0;
  }
  .hint.warn {
    color: var(--busy);
  }
</style>
