<script lang="ts">
  import type { Snippet } from "svelte";
  import { slide } from "svelte/transition";
  import { refuse, unfold } from "../lib/motion";
  import { complain } from "../lib/valid";

  // A label, one control with this id, and what there is to say about it. refused
  // is for an answer from the server that is about this field.
  let { id, label, hint = "", warn = false, refused = false, aside, children }: { id: string; label: string; hint?: string; warn?: boolean; refused?: boolean; aside?: Snippet; children: Snippet } = $props();
  let error = $state("");
  let bad = $state(false);
  let box: HTMLDivElement;
  let inside: HTMLDivElement;

  $effect(() => {
    bad = refused;
    if (refused) refuse(inside);
  });

  $effect(() => {
    const el = box.querySelector(`#${CSS.escape(id)}`);
    const about = [error && `${id}-error`, hint && `${id}-hint`].filter(Boolean).join(" ");
    if (about) el?.setAttribute("aria-describedby", about);
    else el?.removeAttribute("aria-describedby");
    if (error || bad) el?.setAttribute("aria-invalid", "true");
    else el?.removeAttribute("aria-invalid");
  });
</script>

<div class="field" bind:this={box} oninvalidcapture={(e) => ((error = complain(e)), refuse(inside))} oninput={() => ((error = ""), (bad = false))}>
  <div class="head"><label for={id}>{label}</label>{@render aside?.()}</div>
  <div class="in" bind:this={inside}>{@render children()}</div>
  {#if error}<p class="error small" id="{id}-error" role="alert" transition:slide={unfold()}>{error}</p>{/if}
  {#if hint}<p class={["hint", { warn }]} id="{id}-hint">{hint}</p>{/if}
</div>

<style>
  .in {
    min-width: 0;
  }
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
