<script lang="ts">
  import type { Snippet } from "svelte";
  import { slide } from "svelte/transition";
  import { unfold } from "../lib/motion";
  import { complain } from "../lib/valid";

  // A label, one control with this id, and what there is to say about it.
  let { id, label, hint = "", warn = false, aside, children }: { id: string; label: string; hint?: string; warn?: boolean; aside?: Snippet; children: Snippet } = $props();
  let error = $state("");
  let box: HTMLDivElement;

  $effect(() => {
    const el = box.querySelector(`#${CSS.escape(id)}`);
    const about = [error && `${id}-error`, hint && `${id}-hint`].filter(Boolean).join(" ");
    if (about) el?.setAttribute("aria-describedby", about);
    else el?.removeAttribute("aria-describedby");
    if (error) el?.setAttribute("aria-invalid", "true");
    else el?.removeAttribute("aria-invalid");
  });
</script>

<div class="field" bind:this={box} oninvalidcapture={(e) => (error = complain(e))} oninput={() => (error = "")}>
  <div class="head"><label for={id}>{label}</label>{@render aside?.()}</div>
  {@render children()}
  {#if error}<p class="error small" id="{id}-error" role="alert" transition:slide={unfold()}>{error}</p>{/if}
  {#if hint}<p class={["hint", { warn }]} id="{id}-hint">{hint}</p>{/if}
</div>

<style>
  .head {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    font-weight: 650;
  }
  .hint.warn {
    color: var(--busy);
  }
</style>
