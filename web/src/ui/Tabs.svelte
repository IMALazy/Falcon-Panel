<script lang="ts">
  import { marker } from "../lib/marker";

  // Links to sibling pages, with a line that slides to the open one.
  let { label, tabs, current }: { label: string; tabs: { id: string; label: string; href: string }[]; current: string } = $props();
</script>

<nav aria-label={label} {@attach marker('[aria-current="page"]', current)}>
  {#each tabs as x (x.id)}<a href={x.href} aria-current={x.id === current ? "page" : undefined}>{x.label}</a>{/each}
  <span class="mark" aria-hidden="true"></span>
</nav>

<style>
  nav {
    position: relative;
    display: flex;
    gap: 0 1.5rem;
  }
  a {
    flex: none;
    display: inline-flex;
    align-items: center;
    min-height: 44px;
    color: var(--soft);
    font-weight: 600;
    text-decoration: none;
    transition: color var(--quick);
  }
  a:hover,
  a[aria-current] {
    color: var(--ink);
  }
  .mark {
    position: absolute;
    top: 0;
    left: 0;
    width: var(--w);
    height: 4px;
    background: var(--ink);
    clip-path: polygon(0 0, 100% 0, calc(100% - 4px) 100%, 0 100%);
    transform: translate(var(--x), calc(var(--y) + var(--h) - 4px));
  }
  nav:global([data-none]) .mark {
    visibility: hidden;
  }
  nav:global([data-ready]) .mark {
    transition:
      transform var(--smooth) var(--ease),
      width var(--smooth) var(--ease);
  }
</style>
