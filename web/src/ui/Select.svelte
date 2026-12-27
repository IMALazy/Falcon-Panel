<script lang="ts" module>
  export interface Option<T> {
    value: T;
    label: string;
    disabled?: boolean;
  }
</script>

<script lang="ts" generics="T extends string | number">
  import { drop } from "../lib/motion";

  // One choice from a list. Works with arrows, Home, End, Enter, Escape and by
  // typing the start of a name. label names it where no <label> does.
  let { id, label, value = $bindable(), options, placeholder = "", disabled = false, onchange }: { id?: string; label?: string; value: T; options: Option<T>[]; placeholder?: string; disabled?: boolean; onchange?: (v: T) => void } = $props();

  const uid = $props.id();
  let button: HTMLButtonElement;
  let list = $state.raw<HTMLUListElement>();
  let open = $state(false);
  let at = $state(0);
  const chosen = $derived(options.find((o) => o.value === value));

  // Without a choice nothing is marked, except for someone on the keyboard, who
  // needs a place to start from.
  function show(keyed = false) {
    if (disabled || !options.length) return;
    at = options.findIndex((o) => o.value === value);
    if (at < 0 && keyed) go(0, 1);
    open = true;
    button.focus({ preventScroll: true }); // Safari does not do this on a click
  }

  function pick(i: number) {
    const o = options[i];
    if (!o || o.disabled) return;
    open = false;
    if (o.value === value) return;
    value = o.value;
    onchange?.(o.value);
  }

  // go moves by some steps and past whatever cannot be chosen.
  function go(to: number, by: number) {
    let i = Math.max(0, Math.min(options.length - 1, to));
    while (options[i]?.disabled) i += by;
    if (options[i]) at = i;
  }

  let typed = "";
  let timer = 0;
  function type(key: string) {
    clearTimeout(timer);
    timer = window.setTimeout(() => (typed = ""), 700);
    typed += key.toLowerCase();
    const i = options.findIndex((o) => !o.disabled && o.label.toLowerCase().startsWith(typed));
    if (i >= 0) at = i;
  }

  function keys(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const letter = e.key.length === 1 && (e.key !== " " || typed !== "");
    if (!open) {
      if (!letter && !["ArrowDown", "ArrowUp", "Enter", " "].includes(e.key)) return;
      show(true);
      if (letter) type(e.key);
    } else if (letter) type(e.key);
    else if (e.key === "ArrowDown") go(at + 1, 1);
    else if (e.key === "ArrowUp") go(at - 1, -1);
    else if (e.key === "PageDown") go(at + 8, -1);
    else if (e.key === "PageUp") go(at - 8, 1);
    else if (e.key === "Home") go(0, 1);
    else if (e.key === "End") go(options.length - 1, -1);
    else if (e.key === "Enter" || e.key === " ") pick(at);
    else if (e.key === "Escape") open = false;
    else return;
    e.preventDefault();
    e.stopPropagation(); // Escape closes this, not what is around it
  }

  // The list lives above everything else, so no box can cut it off.
  function place(el: HTMLElement) {
    el.showPopover();
    const r = button.getBoundingClientRect();
    const below = innerHeight - r.bottom - 12;
    const up = below < Math.min(el.scrollHeight, 240) && r.top > below;
    el.style.minWidth = `${r.width}px`;
    el.style.maxHeight = `${Math.min(340, up ? r.top - 12 : below)}px`;
    el.style.left = `${Math.max(8, Math.min(r.left, document.documentElement.clientWidth - el.offsetWidth - 8))}px`;
    if (up) {
      el.style.bottom = `${innerHeight - r.top + 4}px`;
      el.style.setProperty("--from", "6px");
    } else el.style.top = `${r.bottom + 4}px`;
    const away = (e: Event) => {
      if (e.type === "resize" || !el.contains(e.target as Node)) open = false;
    };
    addEventListener("scroll", away, true);
    addEventListener("resize", away);
    return () => {
      removeEventListener("scroll", away, true);
      removeEventListener("resize", away);
    };
  }

  $effect(() => {
    if (open) list?.children[at]?.scrollIntoView({ block: "nearest" });
  });
</script>

<div class="select">
  <button
    {id}
    class="control"
    type="button"
    bind:this={button}
    role="combobox"
    aria-label={label}
    aria-haspopup="listbox"
    aria-expanded={open}
    aria-controls="{uid}-list"
    aria-activedescendant={open && at >= 0 ? `${uid}-${at}` : undefined}
    {disabled}
    onclick={() => (open ? (open = false) : show())}
    onkeydown={keys}
    onblur={() => (open = false)}
  >
    <span>{chosen?.label ?? placeholder}</span>
    <svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path fill="currentColor" d="M0 3h12L7 10H5z" /></svg>
  </button>
  {#if open}
    <ul bind:this={list} {@attach place} transition:drop id="{uid}-list" role="listbox" aria-label={label ?? placeholder} popover="manual">
      {#each options as o, i (o.value)}
        <!-- The button keeps the focus and handles every key. -->
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <li id="{uid}-{i}" role="option" aria-selected={o.value === value} aria-disabled={o.disabled} class={{ at: i === at }} onpointerdown={(e) => e.preventDefault()} onpointermove={() => o.disabled || (at = i)} onclick={() => pick(i)}>
          {o.label}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .select {
    min-width: 0;
  }
  button {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    text-align: left;
    cursor: pointer;
  }
  button span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  svg {
    flex: none;
    transition: transform var(--smooth) var(--ease);
  }
  [aria-expanded="true"] svg {
    transform: scaleY(-1);
  }
  ul {
    position: fixed;
    inset: auto;
    max-width: calc(100vw - 16px);
    margin: 0;
    padding: 4px;
    border: 2px solid var(--ink);
    border-radius: 6px;
    background: var(--bg);
    color: var(--ink);
    font-size: 1rem;
    font-weight: 400;
    list-style: none;
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  li {
    display: flex;
    align-items: center;
    min-height: 44px;
    padding: 0.3rem 1.6rem 0.3rem 0.7rem;
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  .at {
    background: var(--raised);
  }
  li[aria-selected="true"] {
    background: var(--ink);
    color: var(--on-ink);
    font-weight: 650;
    border-radius: 3px;
  }
  li.at[aria-selected="true"] {
    background: color-mix(in srgb, var(--ink) 80%, var(--bg));
  }
  li[aria-disabled="true"] {
    color: var(--soft);
    cursor: not-allowed;
  }
</style>
