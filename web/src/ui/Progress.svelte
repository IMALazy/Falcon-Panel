<script lang="ts">
  import type { Status } from "../lib/api";
  import { bytes, t } from "../lib/i18n.svelte";
  let { value }: { value: NonNullable<Status["progress"]> } = $props();
  const label = $derived(t(value.step === "java" ? "progress.java" : "progress.server"));
</script>

<div>
  <progress max={value.total || 1} value={value.total ? value.done : undefined} aria-label={label}></progress>
  <p class="small num">{label} {value.total ? `${bytes(value.done)} / ${bytes(value.total)}` : ""}</p>
</div>

<style>
  progress {
    display: block;
    width: 100%;
    height: 8px;
    border: 0;
    border-radius: 4px;
    background: var(--line);
    overflow: hidden;
    accent-color: var(--busy-fill);
  }
  progress::-webkit-progress-bar {
    background: var(--line);
  }
  progress::-webkit-progress-value {
    background: var(--busy-fill);
  }
  progress::-moz-progress-bar {
    background: var(--busy-fill);
  }
</style>
