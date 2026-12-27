<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { vanish, waiting } from "../lib/motion";

  // The shape of a list that is still on its way, so the page does not jump
  // when it arrives.
  let { rows, tall = false }: { rows: number; tall?: boolean } = $props();

  $effect(() => {
    let seen = false;
    const timer = setTimeout(() => {
      seen = true;
      waiting.seen++;
    }, 250);
    return () => {
      clearTimeout(timer);
      if (seen) waiting.seen--;
    };
  });
</script>

<div class={{ tall }} out:vanish>
  <p class="unseen" role="status">{t("app.loading")}</p>
  {#each { length: rows }, i (i)}
    <div class="line" aria-hidden="true" style:--w="{[34, 26, 42, 30][i % 4]}%"><i></i><b></b></div>
  {/each}
</div>

<style>
  /* Most lists arrive before anyone needs to be told to wait. */
  div:not(.line) {
    display: grid;
    animation: late 0.15s 0.25s backwards;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    height: 57px;
    border-bottom: 1px solid var(--line);
  }
  i {
    width: 20px;
    height: 20px;
    background: var(--line);
    clip-path: polygon(25% 0, 100% 0, 75% 100%, 0 100%);
  }
  b {
    width: var(--w);
    height: 0.8rem;
    background: var(--line);
    clip-path: var(--cut);
    animation: breathe 1.4s ease-in-out infinite;
  }
  .tall:not(.line) {
    gap: 0.75rem;
  }
  .tall .line {
    height: 88px;
    gap: 1.25rem;
    border: 0;
    border-radius: 0 6px 6px 0;
    background: var(--raised);
  }
  .tall i {
    width: 56px;
    height: 100%;
    clip-path: polygon(0 0, 100% 0, 45% 100%, 0 100%);
  }
  @keyframes late {
    from {
      opacity: 0;
    }
  }
  @keyframes breathe {
    50% {
      opacity: 0.45;
    }
  }
  @media (max-width: 820px) {
    .tall .line {
      height: 132px;
      gap: 0.9rem;
    }
    .tall i {
      width: 34px;
    }
  }
</style>
