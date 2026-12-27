<script lang="ts">
  import type { Snippet } from "svelte";

  // What to say, and to do, where there is nothing yet.
  let { title, about = "", children }: { title: string; about?: string; children?: Snippet } = $props();
</script>

<div class="empty">
  <h2>{title}</h2>
  {#if about}<p class="soft">{about}</p>{/if}
  {#if children}<div class="row">{@render children()}</div>{/if}
</div>

<style>
  .empty {
    display: grid;
    gap: 0.5rem;
    justify-items: start;
    padding: 2.5rem 2.5rem 2.5rem 5rem;
    background: linear-gradient(105deg, var(--ink) 2.2rem, var(--raised) calc(2.2rem + 1px));
    border-radius: 0 6px 6px 0;
  }
  p {
    max-width: 38rem;
  }
  .row {
    margin-top: 1rem;
  }
  @media (max-width: 820px) {
    .empty {
      padding: 2rem 1.25rem 2rem 4rem;
    }
  }
</style>
