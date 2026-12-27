<script lang="ts">
  import { tick } from "svelte";
  import { SvelteMap, SvelteSet } from "svelte/reactivity";
  import { copy, notify } from "../lib/app.svelte";
  import { t, type Key } from "../lib/i18n.svelte";
  import { menu, openMenu, toggleMenu, type Item } from "../lib/menu.svelte";
  import { refuse } from "../lib/motion";
  import { COMPOUND, holds, inside, LIST, read, show, snbt, STRING, twin, type Nbt, type Node, type Value } from "../lib/nbt";
  import Dialog from "./Dialog.svelte";
  import Field from "./Field.svelte";
  import Icon from "./Icon.svelte";
  import Search from "./Search.svelte";
  import Select from "./Select.svelte";

  // A tree of Minecraft data to look through and edit. dirty says whether it
  // differs from what was last saved.
  let { nbt, readonly, dirty = $bindable(false), onsave }: { nbt: Nbt; readonly: boolean; dirty?: boolean; onsave: () => void } = $props();

  interface Row {
    node: Node;
    parent: Node | null;
    depth: number;
    index: number;
    open: boolean;
    more: number; // how many are left out after this one
  }

  const typeName = (n: number) => t(`nbt.type_${n}` as Key);
  const PAGE = 200;

  // The nodes are plain objects, as there can be a great many. rev counts edits.
  let rev = $state(0);
  // svelte-ignore state_referenced_locally
  const open = new SvelteSet<Node>([nbt.root, ...(inside(nbt.root).length === 1 ? inside(nbt.root) : [])]);
  const shown = new SvelteMap<Node, number>();
  let at = $state.raw<Node | null>(null);
  let query = $state("");
  let tree: HTMLElement;

  const found = $derived.by(() => {
    void rev;
    const q = query.trim().toLowerCase();
    if (!q) return null;
    const hits = new Set<Node>();
    const above = new Set<Node>();
    const seek = (n: Node): boolean => {
      const hit = n.name.toLowerCase().includes(q) || (!holds(n) && String(n.value).toLowerCase().includes(q));
      if (hit) hits.add(n);
      let below = false;
      for (const c of inside(n)) below = seek(c) || below;
      if (below) above.add(n);
      return hit || below;
    };
    seek(nbt.root);
    return { hits, above };
  });

  const rows = $derived.by(() => {
    void rev;
    const out: Row[] = [];
    const walk = (node: Node, parent: Node | null, depth: number, index: number, all: boolean) => {
      const spread = holds(node) && (open.has(node) || !!found?.above.has(node));
      out.push({ node, parent, depth, index, open: spread, more: 0 });
      if (!spread) return;
      all ||= !!found?.hits.has(node) && open.has(node);
      const most = shown.get(node) ?? PAGE;
      const kids = inside(node);
      let n = 0;
      for (let i = 0; i < kids.length; i++) {
        if (found && !all && !found.hits.has(kids[i]) && !found.above.has(kids[i])) continue;
        if (n++ >= most) {
          out.push({ node, parent, depth: depth + 1, index: -1, open: false, more: kids.length - i });
          break;
        }
        walk(kids[i], node, depth + 1, i, all);
      }
    };
    walk(nbt.root, null, 0, 0, false);
    return out;
  });
  const now = $derived(rows.some((r) => r.node === at) ? at : rows[0].node);

  // Every edit is a step that can be taken back.
  interface Step {
    go: () => void;
    back: () => void;
    show: Node;
  }
  let steps: Step[] = [];
  let pos = $state(0);
  let size = $state(0);
  let saved = $state(0);
  $effect(() => {
    dirty = pos !== saved;
  });
  export const settled = () => (saved = pos);

  function take(s: Step) {
    if (saved > pos) saved = -1;
    steps = [...steps.slice(0, pos), s];
    s.go();
    size = ++pos;
    rev++;
  }
  function undo() {
    if (!pos) return;
    const s = steps[--pos];
    s.back();
    rev++;
    focus(s.show);
  }
  function redo() {
    if (pos >= size) return;
    const s = steps[pos++];
    s.go();
    rev++;
    focus(s.show);
  }

  async function focus(n: Node) {
    at = n;
    await tick();
    const el = tree.querySelector<HTMLElement>('[role="treeitem"][tabindex="0"]');
    el?.focus();
    el?.scrollIntoView({ block: "nearest" }); // a closing dialog still holds the focus
  }

  // Changing a name or a value, on the spot.
  let edit = $state<{ what: "name" | "value"; bad: boolean } | null>(null);
  let typed = $state(""); // by itself, as the field outlives the edit for a moment
  let editing = $state.raw<Node | null>(null);

  function start(node: Node, parent: Node | null, what: "name" | "value") {
    if (readonly || (what === "value" && holds(node)) || (what === "name" && parent?.type !== COMPOUND)) return;
    at = editing = node;
    typed = what === "name" ? node.name : show(node);
    edit = { what, bad: false };
  }
  const taken = (parent: Node, name: string, but?: Node) => inside(parent).some((c) => c !== but && c.name === name);

  function commit(el: HTMLElement, parent: Node | null, leaving = false) {
    if (!edit || !editing) return;
    const node = editing;
    const { what } = edit;
    const text = typed;
    const was: Value = what === "name" ? node.name : node.value;
    const to = what === "name" ? (parent && taken(parent, text, node) ? null : text) : read(node.type, text, nbt.little);
    if (to === null && !leaving) {
      edit.bad = true;
      refuse(el);
      return;
    }
    edit = editing = null;
    if (to !== null && text !== (what === "name" ? was : show(node))) {
      const set = (v: Value) => (what === "name" ? (node.name = v as string) : (node.value = v));
      take({ go: () => set(to), back: () => set(was), show: node });
    }
    if (!leaving) focus(node);
  }

  function insert(parent: Node, node: Node, index: number) {
    const kids = inside(parent);
    const of = parent.of;
    take({
      go: () => {
        kids.splice(index, 0, node);
        if (parent.type === LIST) parent.of = node.type;
      },
      back: () => {
        kids.splice(index, 1);
        parent.of = of;
      },
      show: parent,
    });
    open.add(parent);
    focus(node);
  }

  function remove(node: Node, parent: Node) {
    const kids = inside(parent);
    const index = kids.indexOf(node);
    take({ go: () => kids.splice(index, 1), back: () => kids.splice(index, 0, node), show: parent });
    focus(kids[index] ?? kids[index - 1] ?? parent);
  }

  function double(node: Node, parent: Node) {
    const more = twin(node);
    if (parent.type === COMPOUND) for (let i = 2; taken(parent, more.name); i++) more.name = `${node.name}_${i}`;
    insert(parent, more, inside(parent).indexOf(node) + 1);
  }

  // Adding something new asks for a name and a type.
  let adding = $state.raw<Node | null>(null);
  let form = $state({ name: "", type: STRING, text: "", error: "" });
  const fixed = $derived(adding?.type === LIST && inside(adding).length > 0);

  function add(parent: Node) {
    form = { name: "", type: parent.type === LIST && inside(parent).length ? parent.of : STRING, text: "", error: "" };
    adding = parent;
  }
  function create(e: SubmitEvent) {
    e.preventDefault();
    if (!adding) return;
    form.error = "";
    const named = adding.type === COMPOUND;
    const value = read(form.type, form.text || (form.type >= 1 && form.type <= 6 ? "0" : ""), nbt.little);
    if (named && taken(adding, form.name)) form.error = t("nbt.taken");
    else if (value === null) form.error = t("nbt.unfit", { type: typeName(form.type) });
    if (form.error || value === null) return;
    const parent = adding;
    adding = null;
    insert(parent, { name: named ? form.name : "", type: form.type, value, of: 0 }, inside(parent).length);
  }

  function spread(n: Node, on: boolean) {
    let left = 2000;
    const go = (x: Node) => {
      if (!holds(x) || (on && left-- <= 0)) return;
      if (on) open.add(x);
      else open.delete(x);
      inside(x).forEach(go);
    };
    go(n);
  }

  function actions({ node, parent }: Row): [string, Item[]] {
    const all: Item[] = [];
    if (!readonly && !holds(node)) all.push({ label: t("nbt.edit"), run: () => start(node, parent, "value") });
    if (!readonly && parent?.type === COMPOUND) all.push({ label: t("files.rename"), run: () => start(node, parent, "name") });
    if (!readonly && holds(node)) all.push({ label: t("nbt.add"), run: () => add(node) });
    if (holds(node)) all.push({ label: t("nbt.open_all"), run: () => spread(node, true) }, { label: t("nbt.close_all"), run: () => spread(node, false) });
    all.push({ label: t("nbt.copy"), run: async () => notify((await copy(snbt(node))) ? t("app.copied") : t("app.copy_failed")) });
    if (!readonly && parent) all.push({ label: t("nbt.double"), run: () => double(node, parent) }, { label: t("app.delete"), run: () => remove(node, parent), danger: true });
    return [t("files.actions", { name: node.name || label(node, parent) }), all];
  }

  const label = (n: Node, parent: Node | null) => n.name || (parent ? `${inside(parent).indexOf(n) + 1}` : t("nbt.root"));

  // What a group is about, so a list of items reads as items.
  function about(n: Node): string {
    const kids = inside(n);
    const id = n.type === COMPOUND ? kids.find((c) => c.type === STRING && /^(id|name)$/i.test(c.name)) : undefined;
    return (id ? `${id.value}, ` : "") + t("nbt.holds", { n: kids.length });
  }
  const brief = (s: string) => (s.length > 200 ? s.slice(0, 200) + "…" : s);

  function flip(n: Node) {
    if (!holds(n)) return;
    if (open.has(n)) open.delete(n);
    else open.add(n);
  }

  function keys(e: KeyboardEvent) {
    if (!(e.target instanceof HTMLElement) || e.target.getAttribute("role") !== "treeitem") return;
    const own = rows.filter((r) => !r.more);
    const i = own.findIndex((r) => r.node === now);
    const r = own[i];
    if (e.key === "ArrowDown") own[i + 1] && focus(own[i + 1].node);
    else if (e.key === "ArrowUp") own[i - 1] && focus(own[i - 1].node);
    else if (e.key === "Home") focus(own[0].node);
    else if (e.key === "End") focus(own.at(-1)!.node);
    else if (e.key === "ArrowRight" && holds(r.node)) r.open ? own[i + 1] && focus(own[i + 1].node) : open.add(r.node);
    else if (e.key === "ArrowLeft") open.has(r.node) ? open.delete(r.node) : r.parent && focus(r.parent);
    else if (e.key === "Enter" || e.key === " ") holds(r.node) ? flip(r.node) : start(r.node, r.parent, "value");
    else if (e.key === "F2") start(r.node, r.parent, "name");
    else if (e.key === "Delete" && !readonly && r.parent) remove(r.node, r.parent);
    else return;
    e.preventDefault();
  }

  // Undo, redo and save work wherever the focus is, except in a field.
  function global(e: KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
    const k = e.key.toLowerCase();
    const field = e.target instanceof HTMLInputElement;
    if (k === "s") onsave();
    else if (field || readonly || adding) return;
    else if (k === "z") e.shiftKey ? redo() : undo();
    else if (k === "y") redo();
    else return;
    e.preventDefault();
  }

  const begin = (el: HTMLInputElement) => {
    el.focus();
    el.select();
  };
</script>

<svelte:window onkeydown={global} />

{#snippet field(parent: Node | null)}
  {#if edit}
    <input
      class={["mono", { short: edit.what === "name" }]}
      aria-label={t(edit.what === "name" ? "files.new_name" : "nbt.edit")}
      aria-invalid={edit.bad ? "true" : undefined}
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
      bind:value={typed}
      {@attach begin}
      oninput={() => edit && (edit.bad = false)}
      onblur={(e) => commit(e.currentTarget, parent, true)}
      onkeydown={(e) => {
        if (e.key === "Enter") commit(e.currentTarget, parent);
        else if (e.key === "Escape" && editing) {
          const n = editing;
          edit = editing = null;
          focus(n);
        } else return;
        e.preventDefault();
        e.stopPropagation();
      }}
    />
  {/if}
{/snippet}

<div class="tools">
  <div class="find"><Search label={t("nbt.search")} bind:value={query} /></div>
  {#if found}<p class="small soft num" role="status">{t("nbt.hits", { n: found.hits.size })}</p>{/if}
  {#if !readonly}
    <div class="steps">
      <button class="icon" type="button" aria-label={t("editor.undo")} disabled={!pos} onclick={undo}><Icon name="undo" /></button>
      <button class="icon" type="button" aria-label={t("editor.redo")} disabled={pos >= size} onclick={redo}><Icon name="redo" /></button>
    </div>
  {/if}
</div>

<!-- svelte-ignore a11y_interactive_supports_focus -->
<div class="tree mono" role="tree" aria-label={t("nbt.label")} bind:this={tree} onkeydown={keys}>
  {#each rows as r (r.more ? `${r.depth}:${rows.indexOf(r)}` : r.node)}
    {#if r.more}
      <div class="line" role="none" style:--depth={r.depth}><button type="button" class="link" onclick={() => shown.set(r.node, (shown.get(r.node) ?? PAGE) + PAGE)}>{t("nbt.more", { n: r.more })}</button></div>
    {:else}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div
        class={["line", { on: r.node === at && !!menu.now?.from?.closest(".tree"), group: holds(r.node) }]}
        role="treeitem"
        aria-level={r.depth + 1}
        aria-expanded={holds(r.node) ? r.open : undefined}
        aria-selected={r.node === now}
        tabindex={r.node === now ? 0 : -1}
        style:--depth={r.depth}
        onfocus={() => (at = r.node)}
        onclick={(e) => {
          at = r.node;
          if (holds(r.node) && !(e.target as Element).closest("input, .more")) flip(r.node);
        }}
        oncontextmenu={(e) => {
          if (e.shiftKey || (e.target as Element).closest("input")) return;
          e.preventDefault();
          at = r.node;
          openMenu(...actions(r), e.currentTarget.querySelector<HTMLElement>(".more"), { x: e.clientX, y: e.clientY });
        }}
      >
        <svg class={{ turned: r.open }} viewBox="0 0 12 12" width="10" aria-hidden="true">{#if holds(r.node)}<path fill="currentColor" d="M3 0v12l7-5V5z" />{/if}</svg>
        {#if editing === r.node && edit?.what === "name"}
          {@render field(r.parent)}
        {:else}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <span class={["name", { index: !r.node.name }]} ondblclick={() => start(r.node, r.parent, "name")}>{r.node.name || (r.parent ? r.index + 1 : t("nbt.root"))}</span>
        {/if}
        {#if editing === r.node && edit?.what === "value"}
          {@render field(r.parent)}
        {:else if holds(r.node)}
          <span class="about">{about(r.node)}</span>
        {:else if readonly}
          <span class="value" data-type={r.node.type}>{brief(show(r.node))}</span>
        {:else}
          <button type="button" class="value" tabindex="-1" data-type={r.node.type} onclick={() => start(r.node, r.parent, "value")}>{brief(show(r.node)) || "\u00a0"}</button>
        {/if}
        <span class="type">{typeName(r.node.type)}</span>
        <button type="button" class="icon more" tabindex="-1" aria-label={t("files.actions", { name: label(r.node, r.parent) })} aria-haspopup="menu" onclick={(e) => ((at = r.node), toggleMenu(...actions(r), e.currentTarget))}><Icon name="more" size={18} /></button>
      </div>
    {/if}
  {/each}
  {#if found && !found.hits.size}<p class="none">{t("nbt.nothing")}</p>{/if}
</div>

{#if adding}
  <Dialog titled="nbt-add" onclose={() => (adding = null)}>
    <form onsubmit={create}>
      <h2 id="nbt-add">{t("nbt.add_to", { name: label(adding, null) })}</h2>
      {#if adding.type === COMPOUND}
        <Field id="nbt-name" label={t("nbt.name")}><input id="nbt-name" class="mono" bind:value={form.name} required autocomplete="off" autocapitalize="none" spellcheck="false" /></Field>
      {/if}
      <Field id="nbt-type" label={t("nbt.type")}>
        <Select id="nbt-type" bind:value={form.type} disabled={fixed} options={[STRING, 1, 2, 3, 4, 5, 6, COMPOUND, LIST, 7, 11, 12].map((v) => ({ value: v, label: typeName(v) }))} />
      </Field>
      {#if form.type !== LIST && form.type !== COMPOUND}
        <Field id="nbt-value" label={t("nbt.value")} hint={[7, 11, 12].includes(form.type) ? t("nbt.array_hint") : ""}><input id="nbt-value" class="mono" bind:value={form.text} autocomplete="off" autocapitalize="none" spellcheck="false" /></Field>
      {/if}
      {#if form.error}<p class="error" role="alert">{form.error}</p>{/if}
      <div class="row">
        <button class="button main">{t("nbt.add")}</button>
        <button class="button" type="button" onclick={() => (adding = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  </Dialog>
{/if}

<style>
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem 1rem;
  }
  .find {
    flex: 0 1 22rem;
  }
  .steps {
    display: flex;
    margin-left: auto;
  }
  .steps .icon:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
  .tree {
    max-height: max(22rem, calc(100dvh - 22rem));
    padding: 0.4rem 0;
    border: 1px solid var(--field);
    border-radius: 6px;
    overflow: auto;
    font-size: 0.875rem;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: 34px;
    padding: 0 0.4rem 0 calc(0.8rem + var(--depth) * 1.25rem);
    /* One faint line for every level, to follow with the eye. */
    background: repeating-linear-gradient(to right, transparent 0 calc(1.25rem - 1px), var(--line) calc(1.25rem - 1px) 1.25rem) 1.1rem 0 / calc(var(--depth) * 1.25rem) 100% no-repeat;
  }
  .group {
    cursor: pointer;
  }
  .line:hover,
  .on {
    background-color: var(--raised);
  }
  .line:focus-visible {
    outline-offset: -3px;
  }
  .line > svg {
    flex: none;
    transition: transform var(--smooth) var(--ease);
  }
  .turned {
    transform: rotate(90deg);
  }
  .name {
    flex: none;
    max-width: 50%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: pre;
    font-weight: 700;
  }
  .index,
  .about,
  .type {
    color: var(--soft);
  }
  .index {
    font-weight: 400;
  }
  .about,
  .value {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .value {
    color: var(--busy);
  }
  .value[data-type="8"] {
    color: var(--run);
  }
  button.value {
    align-self: stretch;
    padding: 0 0.3rem;
    margin-left: -0.3rem;
    border: 0;
    background: none;
    font: inherit;
    text-align: left;
    cursor: text;
  }
  button.value:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .type {
    flex: none;
    margin-left: auto;
    padding-left: 0.6rem;
    font-family: "Figtree Variable", system-ui, sans-serif;
    font-size: 0.8rem;
  }
  .more {
    flex: none;
    width: 34px;
    height: 34px;
  }
  .line input:not([type="checkbox"]) {
    flex: 1 1 8rem;
    min-width: 0;
    min-height: 32px;
    font-size: inherit;
  }
  .line input.short {
    flex: 0 1 16rem;
  }
  .none {
    padding: 0.8rem 1rem;
  }
  @media (pointer: coarse), (max-width: 820px) {
    .line {
      min-height: 44px;
      padding-left: calc(0.6rem + var(--depth) * 0.75rem);
      background-image: none;
    }
    .more {
      width: 44px;
      height: 44px;
    }
    .find {
      flex: 1 1 14rem;
    }
  }
  @media (max-width: 640px) {
    .type {
      display: none;
    }
    .more {
      margin-left: auto;
    }
  }
</style>
