<script lang="ts">
  import { untrack } from "svelte";
  import { sweep } from "../lib/motion";
  import type { Tone } from "./power";

  // Fills its box with the colour of a state. A new state crosses the old one.
  let { tone }: { tone: Tone } = $props();
  let old = $state(untrack(() => tone));
</script>

<span class="tone" data-tone={old} aria-hidden="true"></span>
{#key tone}<span class="tone" data-tone={tone} in:sweep onintroend={() => (old = tone)} aria-hidden="true"></span>{/key}

<style>
  .tone {
    --tone: var(--off-fill);
    position: absolute;
    inset: 0;
    background: var(--tone);
  }
  .tone[data-tone="run"] {
    --tone: var(--run-fill);
  }
  .tone[data-tone="busy"] {
    --tone: var(--busy-fill);
  }
  .tone[data-tone="bad"] {
    --tone: var(--bad-fill);
  }
</style>
