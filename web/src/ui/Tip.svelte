<script lang="ts">
  import { drop } from "../lib/motion";
  import { tip } from "../lib/tip.svelte";

  // Names a button that is only a picture, for a mouse that rests on it and for
  // the keyboard. The words are its aria-label, so nothing is read twice.
  let timer = 0;

  function find(e: Event) {
    const b = e.target instanceof Element ? e.target.closest<HTMLElement>(".icon[aria-label], [data-tip]") : null;
    // Words that are cut off are shown in full; the others already are.
    if (b?.dataset.tip && ![...b.children].some((x) => x.scrollWidth > x.clientWidth)) return null;
    return b && b.getAttribute("aria-expanded") !== "true" ? b : null;
  }
  function show(from: HTMLElement) {
    if (from.isConnected) tip.now = { text: from.dataset.tip ?? from.getAttribute("aria-label")!, from };
  }
  function hide() {
    clearTimeout(timer);
    tip.now = null;
  }
  function over(e: PointerEvent) {
    if (e.pointerType !== "mouse") return;
    const b = find(e);
    if (b === tip.now?.from) return;
    const open = tip.now !== null;
    hide();
    if (!b) return;
    // The next one along needs no second wait.
    if (open) show(b);
    else timer = window.setTimeout(() => show(b), 450);
  }
  function focused(e: FocusEvent) {
    hide();
    const b = find(e);
    if (b?.matches(":focus-visible")) show(b);
  }

  const place = (from: HTMLElement) => (node: HTMLElement) => {
    node.showPopover();
    const r = from.getBoundingClientRect();
    const { width, height } = node.getBoundingClientRect();
    const up = r.bottom + 8 + height > innerHeight;
    node.style.left = Math.max(8, Math.min(r.left + (r.width - width) / 2, document.documentElement.clientWidth - width - 8)) + "px";
    node.style.top = (up ? r.top - height - 8 : r.bottom + 8) + "px";
    if (up) node.style.setProperty("--from", "6px");
  };
</script>

<svelte:window onpointerover={over} onpointerdowncapture={hide} onfocusin={focused} onfocusout={hide} onkeydowncapture={(e) => e.key === "Escape" && hide()} onscrollcapture={hide} onresize={hide} onhashchange={hide} />
<svelte:document onpointerleave={hide} />

{#each tip.now ? [tip.now] : [] as now (now)}
  <div popover="manual" aria-hidden="true" {@attach place(now.from)} in:drop>{now.text}</div>
{/each}

<style>
  div {
    position: fixed;
    inset: auto;
    max-width: min(18rem, 100vw - 1rem);
    margin: 0;
    padding: 0.3rem 0.7rem;
    border: 0;
    border-radius: 4px;
    background: var(--ink);
    color: var(--on-ink);
    font-size: 0.875rem;
    font-weight: 600;
    overflow-wrap: anywhere;
    pointer-events: none;
  }
</style>
