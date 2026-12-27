<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  let { text = t("app.loading") }: { text?: string } = $props();
</script>

<p role="status">{text}</p>

<style>
  /* Most things arrive before anyone needs to be told to wait. */
  p {
    animation: late 0.15s 0.25s backwards;
    color: var(--soft);
  }
  @keyframes late {
    from {
      opacity: 0;
    }
  }
</style>
