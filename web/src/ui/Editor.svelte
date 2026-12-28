<script lang="ts">
  import { onMount } from "svelte";
  import type { Handle } from "../lib/editor";
  import { t } from "../lib/i18n.svelte";
  import { track } from "../lib/loading";
  import Icon from "./Icon.svelte";

  // The editor is only downloaded when someone opens a file.
  let { name, text, readonly, line = 0, onchange, onsave }: { name: string; text: string; readonly: boolean; line?: number; onchange: (text: string) => void; onsave: () => void } = $props();
  // line is where to begin, for whoever comes from a search.
  let host: HTMLDivElement;
  let edit = $state.raw<Handle>();
  let now = $state({ line: 1, column: 1, lines: 1, picked: 0, undo: false, redo: false });
  let wrap = $state(matchMedia("(max-width: 820px)").matches);

  onMount(() => {
    let gone = false;
    track(import("../lib/editor")).then(async ({ open }) => {
      const h = await open(host, { name, text, readonly, wrap, onchange, onsave, onmove: (s) => (now = s) });
      if (gone) h.close();
      else {
        edit = h;
        if (line) h.go(line);
      }
    });
    return () => {
      gone = true;
      edit?.close();
    };
  });
</script>

<div class="frame">
  <div class="tools" role="toolbar" aria-label={t("editor.tools")}>
    {#if !readonly}
      <button class="icon" type="button" aria-label={t("editor.undo")} disabled={!now.undo} onclick={() => edit?.undo()}><Icon name="undo" /></button>
      <button class="icon" type="button" aria-label={t("editor.redo")} disabled={!now.redo} onclick={() => edit?.redo()}><Icon name="redo" /></button>
    {/if}
    <button class="icon" type="button" aria-label={t(readonly ? "editor.find" : "editor.find_replace")} disabled={!edit} onclick={() => edit?.find()}><Icon name="search" size={18} /></button>
    <button class={["icon", { on: wrap }]} type="button" aria-label={t("editor.wrap")} aria-pressed={wrap} disabled={!edit} onclick={() => edit?.wrap((wrap = !wrap))}><Icon name="wrap" /></button>
    <p class="small soft num">{now.picked ? t("editor.picked", { n: now.picked }) : t("editor.place", { line: now.line, column: now.column })}{#if edit}<span class="of">, {t("editor.lines", { n: now.lines })}</span>{/if}</p>
  </div>
  <div class="editor" bind:this={host}></div>
</div>

<style>
  .frame {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr);
    height: max(22rem, calc(100dvh - 22rem));
    border: 1px solid var(--field);
    border-radius: 6px;
    overflow: hidden;
  }
  .tools {
    display: flex;
    align-items: center;
    padding: 0.2rem;
    border-bottom: 1px solid var(--line);
  }
  .tools .icon:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
  .tools .icon:focus-visible {
    outline-offset: -4px;
  }
  .on {
    background: var(--ink);
    color: var(--on-ink);
  }
  .on:hover:not(:disabled) {
    background: color-mix(in srgb, var(--ink) 80%, var(--bg));
  }
  p {
    margin-left: auto;
    padding: 0 0.8rem;
    text-align: right;
  }
  .editor {
    min-height: 0;
  }
  @media (max-width: 640px) {
    .of {
      display: none;
    }
  }
</style>
