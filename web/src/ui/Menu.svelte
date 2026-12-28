<script lang="ts">
  import { menu, type Item, type Open } from "../lib/menu.svelte";
  import { drop } from "../lib/motion";
  import Icon from "./Icon.svelte";

  let el = $state.raw<HTMLElement>();
  // Only someone on the keyboard needs a first item to start from. For anyone
  // else it would look like a choice already made.
  let keyed = false;

  const place = ({ at, from }: Open) => (node: HTMLElement) => {
    node.showPopover();
    const { width, height } = node.getBoundingClientRect();
    const r = from?.getBoundingClientRect();
    const box = at ?? { x: (r?.right ?? 0) - width, y: (r?.bottom ?? 0) + 6 };
    const up = at ? at.y - height : (r?.top ?? 0) - height - 6;
    const right = document.documentElement.clientWidth;
    node.style.left = Math.max(8, Math.min(box.x, right - width - 8)) + "px";
    const over = box.y + height > innerHeight - 8;
    node.style.top = Math.max(8, over ? up : box.y) + "px";
    if (over) node.style.setProperty("--from", "6px");
    ((keyed && (node.querySelector<HTMLElement>("[aria-checked=true]") ?? node.querySelector<HTMLElement>("[role^=menuitem]"))) || node).focus({ preventScroll: true });
  };

  function close(back = false) {
    const from = menu.now?.from;
    menu.now = null;
    if (back) from?.focus({ preventScroll: true });
  }

  function choose(item: Item) {
    close(true);
    item.run?.();
  }

  function keys(e: KeyboardEvent) {
    const all = [...el!.querySelectorAll<HTMLElement>("[role^=menuitem]")];
    const i = all.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: i + 1, ArrowUp: Math.max(i, 0) - 1 + all.length, Home: 0, End: all.length - 1 }[e.key];
    if (to !== undefined) all[to % all.length].focus();
    else if (e.key === "Escape") close(true);
    else if (e.key === "Tab") return close(true);
    else return;
    e.preventDefault();
    e.stopPropagation();
  }

  // The pointer and the arrows move one and the same mark.
  function point(e: PointerEvent) {
    const item = (e.target as Element).closest<HTMLElement>("[role^=menuitem]");
    if (e.pointerType !== "touch" && item !== document.activeElement) (item ?? el)?.focus({ preventScroll: true });
  }

  function outside(e: Event) {
    keyed = false;
    const to = e.target as Node;
    if (menu.now && !el?.contains(to) && !menu.now.from?.contains(to)) close();
  }

  // The menu stays where it is, so it goes away when its place scrolls. The
  // console scrolls all the time and does not count.
  function scrolled(e: Event) {
    const what = e.target as Node;
    if (what === document || (menu.now?.from && what.contains(menu.now.from))) close();
  }
</script>

<svelte:window onkeydowncapture={() => (keyed = true)} onpointerdowncapture={outside} onresize={() => close()} onhashchange={() => close()} onscrollcapture={scrolled} />

<!-- Keyed, so a menu can leave while the next one opens. -->
{#each menu.now ? [menu.now] : [] as now (now)}
  <div bind:this={el} role="menu" tabindex="-1" popover="manual" aria-label={now.label} {@attach place(now)} transition:drop onkeydown={keys} onpointermove={point} onpointerleave={(e) => e.pointerType !== "touch" && now === menu.now && el?.focus({ preventScroll: true })} oncontextmenu={(e) => e.preventDefault()}>
    {#each now.items as item (item.label)}
      {#if item.href}
        <a role="menuitem" tabindex="-1" href={item.href} download={item.download ? "" : undefined} onclick={() => close(true)}>{item.label}</a>
      {:else}
        <button role={item.on === undefined ? "menuitem" : "menuitemradio"} aria-checked={item.on} tabindex="-1" type="button" class={{ danger: item.danger }} onclick={() => choose(item)}>{item.label}{#if item.on}<Icon name="check" size={16} />{/if}</button>
      {/if}
    {/each}
  </div>
{/each}

<style>
  div {
    position: fixed;
    inset: auto;
    display: grid;
    min-width: 11rem;
    max-width: calc(100vw - 1rem);
    margin: 0;
    padding: 0.3rem;
    border: 2px solid var(--ink);
    border-radius: 6px;
    overflow-y: auto;
    max-height: calc(100dvh - 1rem);
    background: var(--bg);
    color: var(--ink);
  }
  a,
  button {
    min-height: 44px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0 0.9rem;
    border: 0;
    border-radius: 4px;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 600;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
  div:focus {
    outline: 0;
  }
  a:active,
  button:active,
  a:focus,
  button:focus {
    outline: 0;
    background: var(--ink);
    color: var(--on-ink);
  }
  .danger {
    color: var(--bad);
  }
  .danger:active,
  .danger:focus {
    background: var(--bad);
    color: var(--bg);
  }
</style>
