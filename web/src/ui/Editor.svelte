<script lang="ts">
  import { onMount } from "svelte";
  import type { EditorView } from "@codemirror/view";

  // The editor is only downloaded when someone opens a file.
  let { name, text, readonly, onchange, onsave }: { name: string; text: string; readonly: boolean; onchange: (text: string) => void; onsave: () => void } = $props();
  let host: HTMLDivElement;

  onMount(() => {
    let view: EditorView | undefined;
    let gone = false;
    import("../lib/editor").then(async ({ open }) => {
      const v = await open(host, { name, text, readonly, onchange, onsave });
      if (gone) v.destroy();
      else view = v;
    });
    return () => {
      gone = true;
      view?.destroy();
    };
  });
</script>

<div class="editor" bind:this={host}></div>

<style>
  .editor {
    height: max(20rem, calc(100dvh - 24rem));
    border: 1px solid var(--field);
    border-radius: 6px;
    overflow: hidden;
  }
</style>
