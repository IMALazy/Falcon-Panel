<script lang="ts" module>
  export interface Item {
    label: string;
    danger?: boolean;
    href?: string; // a download
    run?: () => void;
  }
</script>

<script lang="ts">
  import { drop } from "../lib/motion";

  // What can be done with one thing, next to the pointer or to its button.
  // above is where it ends when there is no room below, so it never covers its
  // button. back gets the focus again, also before a choice opens a dialog.
  let { label, items, x, y, above = y, back, onclose }: { label: string; items: Item[]; x: number; y: number; above?: number; back?: HTMLElement; onclose: () => void } = $props();

  function close() {
    back?.focus({ preventScroll: true });
    onclose();
  }

  function place(el: HTMLElement) {
    el.showPopover();
    const { offsetWidth: w, offsetHeight: h } = el;
    const up = y + h > innerHeight - 8 && y > innerHeight / 2;
    if (up) el.style.setProperty("--from", "6px");
    el.style.left = `${Math.max(8, Math.min(x, document.documentElement.clientWidth - w - 8))}px`;
    el.style.top = `${Math.max(8, up ? above - h : Math.min(y, innerHeight - h - 8))}px`;
    (el.firstElementChild as HTMLElement).focus({ preventScroll: true });
    const away = (e: Event) => {
      if (e.type === "resize" || !el.contains(e.target as Node)) onclose();
    };
    const events = ["pointerdown", "scroll", "resize"];
    for (const name of events) addEventListener(name, away, true);
    return () => {
      for (const name of events) removeEventListener(name, away, true);
    };
  }

  function keys(e: KeyboardEvent & { currentTarget: HTMLElement }) {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const all = [...e.currentTarget.children] as HTMLElement[];
    const at = all.indexOf(document.activeElement as HTMLElement);
    let to = -1;
    if (e.key === "Tab") return close();
    if (e.key === "Escape") close();
    else if (e.key === "ArrowDown") to = (at + 1) % all.length;
    else if (e.key === "ArrowUp") to = (at - 1 + all.length) % all.length;
    else if (e.key === "Home") to = 0;
    else if (e.key === "End") to = all.length - 1;
    else if (e.key.length === 1 && e.key !== " ") {
      const next = [...all.keys()].map((i) => (at + 1 + i) % all.length);
      to = next.find((i) => items[i].label.toLowerCase().startsWith(e.key.toLowerCase())) ?? at;
    } else return;
    e.preventDefault();
    e.stopPropagation();
    all[to]?.focus();
  }

  function choose(item: Item) {
    close();
    item.run?.();
  }
</script>

<div class="menu" role="menu" tabindex="-1" aria-label={label} popover="manual" {@attach place} transition:drop onkeydown={keys} oncontextmenu={(e) => e.preventDefault()}>
  {#each items as item (item.label)}
    {#if item.href}
      <a role="menuitem" tabindex="-1" href={item.href} download onclick={() => choose(item)}>{item.label}</a>
    {:else}
      <button type="button" role="menuitem" tabindex="-1" class={{ danger: item.danger }} onclick={() => choose(item)}>{item.label}</button>
    {/if}
  {/each}
</div>

<style>
  .menu {
    position: fixed;
    inset: auto;
    min-width: 12rem;
    max-width: calc(100vw - 16px);
    max-height: calc(100dvh - 16px);
    margin: 0;
    padding: 4px;
    border: 2px solid var(--ink);
    border-radius: 6px;
    background: var(--bg);
    color: var(--ink);
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  .menu:popover-open {
    display: grid;
  }
  a,
  button {
    display: flex;
    align-items: center;
    min-height: 44px;
    padding: 0 1rem;
    border: 0;
    border-radius: 3px;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
  a:hover,
  button:hover {
    background: var(--raised);
  }
  .danger {
    color: var(--bad);
  }
  a:focus-visible,
  button:focus-visible {
    background: var(--ink);
    color: var(--on-ink);
    outline-offset: -3px;
  }
  .danger:focus-visible {
    background: var(--bad);
    color: var(--bg);
  }
</style>
