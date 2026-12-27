<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";
  import { t } from "../lib/i18n.svelte";

  let { value = $bindable(), ...rest }: { value: string } & Omit<HTMLInputAttributes, "value" | "type"> = $props();
  let shown = $state(false);
</script>

<div>
  <input {...rest} type={shown ? "text" : "password"} bind:value autocapitalize="none" spellcheck="false" />
  <button type="button" aria-pressed={shown} aria-label={t("form.show_password")} onclick={() => (shown = !shown)}>{t(shown ? "db.hide" : "db.show")}</button>
</div>

<style>
  div {
    position: relative;
  }
  div input:not([type="checkbox"]) {
    padding-right: 8rem;
  }
  button {
    position: absolute;
    inset: 1px 12px 1px auto;
    padding: 0 0.9rem;
    border: 0;
    border-radius: 5px;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 650;
    cursor: pointer;
  }
  button:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  button:focus-visible {
    outline-offset: -4px;
  }
</style>
