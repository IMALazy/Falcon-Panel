<script lang="ts">
  import { swap } from "../lib/motion";

  // Text with numbers that change now and then: the old number fades into the
  // new one in its place. Not for what changes every second.
  let { text }: { text: string } = $props();
</script>

{#each text.split(/(\d+)/) as part, i (i)}{#if i % 2}<span class="n">{#key part}<span transition:swap>{part}</span>{/key}</span>{:else}{part}{/if}{/each}

<style>
  .n {
    display: inline-grid;
  }
  .n > span {
    grid-area: 1 / 1;
  }
</style>
