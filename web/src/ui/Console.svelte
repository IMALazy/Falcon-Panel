<script lang="ts">
  import { onMount, tick } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { has, t, type Key } from "../lib/i18n.svelte";
  import type { Line } from "../lib/live.svelte";
  import Search from "./Search.svelte";
  import Select from "./Select.svelte";
  import Suggest from "./Suggest.svelte";
  import { online } from "../lib/commands";
  import { found, level, passes, pieces, step, type Level } from "../lib/logs";
  import { remember } from "../lib/recall";

  // full is the address of the whole log file, if the person may read files.
  let { id, lines, running, starting, canSend, full }: { id: string; lines: Line[]; running: boolean; starting: boolean; canSend: boolean; full: string } = $props();

  let box: HTMLDivElement;
  let follow = $state(true);
  let text = $state("");
  const past: string[] = [];
  let at = 0;

  // What the server understands is shown after a slash, or on Tab. Escape
  // hides it until something else is typed.
  let helping = $state(false);
  let hidden = $state(false);
  let chosen = $state(-1);
  let suggest = $state<ReturnType<typeof Suggest>>();
  let command = $state.raw<HTMLInputElement>();
  const open = $derived(running && !hidden && (helping || text.startsWith("/")));
  const players = $derived(open ? online(lines.map((l) => l.s)) : []);

  function pick(to: string) {
    text = to;
    helping = true;
    command?.focus();
  }

  // The search only looks at what is loaded, and is forgotten when closed.
  let finding = $state(false);
  let query = $state("");
  let only = $state<Level>("all");
  let current = $state<number | null>(null); // the chosen line
  let field = $state.raw<HTMLInputElement>();
  let opener = $state.raw<HTMLButtonElement>();

  const shown = $derived(only === "all" ? lines : lines.filter((l) => passes(l, only)));
  const hits = $derived(finding && query ? shown.filter((l) => found(show(l), query)).map((l) => l.n) : []);
  const position = $derived(current === null ? 0 : hits.indexOf(current) + 1);

  async function choose(n: number | null) {
    current = n;
    if (n === null) return;
    follow = false;
    await tick();
    const el = box.querySelector<HTMLElement>(`[data-n="${n}"]`);
    if (el) box.scrollTo(0, el.offsetTop - box.offsetTop - (box.clientHeight - el.offsetHeight) / 2);
  }

  async function find() {
    finding = true;
    await tick();
    field?.focus();
  }

  async function close() {
    finding = false;
    query = "";
    only = "all";
    current = null;
    await tick();
    opener?.focus();
  }

  function keys(e: KeyboardEvent) {
    if (e.key === "Escape") close();
    else if (e.key === "Enter" && e.target === field) choose(step(hits, current, e.shiftKey ? -1 : 1));
    else return;
    e.preventDefault();
  }

  function latest() {
    current = null;
    follow = true;
    box.scrollTo(0, box.scrollHeight);
  }

  $effect(() => {
    void shown;
    if (follow) tick().then(() => box?.scrollTo(0, box.scrollHeight));
  });

  // Resizing moves the scroll position too. Only a person scrolling at an
  // unchanged size means "stop following".
  let size = "";
  const measure = () => `${box.clientWidth}x${box.clientHeight}`;
  function onscroll() {
    if (measure() === size && !position) follow = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
  }
  onMount(() => {
    const watch = new ResizeObserver(() => {
      size = measure();
      if (follow) box.scrollTo(0, box.scrollHeight);
    });
    watch.observe(box);
    return () => watch.disconnect();
  });

  const show = (l: Line) => (l.k === "sys" && has("sys." + l.s) ? t(("sys." + l.s) as Key) : l.s);

  async function send(e: SubmitEvent) {
    e.preventDefault();
    if (open && chosen >= 0) {
      suggest?.take();
      return;
    }
    const command = text.trim().replace(/^\//, "");
    if (!command) return;
    try {
      await api("POST", `/servers/${id}/command`, { command });
      if (past.at(-1) !== command) past.push(command);
      at = past.length;
      text = "";
      helping = false;
      remember(id, command);
      current = null;
      follow = true;
    } catch (e) {
      notify(explain(e), true);
    }
  }

  function typing(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Escape" && open) hidden = true;
    else if (e.key === "Tab" && !e.shiftKey && !e.ctrlKey && !e.altKey && !hidden && text.trim()) {
      // With nothing to finish, Tab leaves the box as it does everywhere.
      if (!open) helping = true;
      else if (!suggest?.take()) return;
    } else if (open && suggest?.count() && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      // One place between the last and the first is the box itself.
      const n = suggest.count() + 1;
      chosen = ((chosen + 1 + (e.key === "ArrowDown" ? 1 : -1) + n) % n) - 1;
    } else return earlier(e);
    e.preventDefault();
  }

  function earlier(e: KeyboardEvent) {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    at = Math.max(0, Math.min(past.length, at + (e.key === "ArrowUp" ? -1 : 1)));
    text = past[at] ?? "";
    helping = false;
  }
</script>

<section class="console" aria-label={t("console.label")}>
  {#if finding}
    <!-- Not a form, so Enter here can never send a command. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div class="bar" role="search" onkeydown={keys}>
      <div class="what"><Search bind:field label={t("console.find_label")} bind:value={query} oninput={() => choose(hits.at(-1) ?? null)} /></div>
      <Select
        label={t("console.level")}
        bind:value={only}
        options={[
          { value: "all", label: t("console.level_all") },
          { value: "warn", label: t("console.level_warn") },
          { value: "error", label: t("console.level_error") },
        ]}
      />
      <button class="tool" disabled={!hits.length} onclick={() => choose(step(hits, current, -1))}>{t("console.previous")}</button>
      <button class="tool" disabled={!hits.length} onclick={() => choose(step(hits, current, 1))}>{t("console.next")}</button>
      <button class="tool" onclick={close}>{t("app.close")}</button>
      <p class="num">
        {#if query}{hits.length ? t("console.position", { at: position || "–", total: hits.length }) : t("console.no_match")}{/if}
        {#if full}<a href={full}>{t("console.full")}</a>{/if}
      </p>
    </div>
  {:else}
    <button class="tool find" bind:this={opener} onclick={find}>{t("console.find")}</button>
  {/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="out mono" bind:this={box} {onscroll} role="log" aria-live="off" tabindex="0">
    {#each shown as l (l.n)}
      <div class={[level(l), { now: position && l.n === current }]} data-n={l.n}>{#if finding && query}{#each pieces(show(l), query) as p, i (i)}{#if i % 2}<mark>{p}</mark>{:else}{p}{/if}{/each}{:else}{show(l)}{/if}</div>
    {:else}
      <div class="none">{t(lines.length ? "console.none_left" : "console.empty")}</div>
    {/each}
  </div>
  {#if !follow}
    <button class="latest" onclick={latest}>{t("console.latest")}</button>
  {/if}
  {#if canSend}<form onsubmit={send}>
    {#if open}<Suggest {id} {text} {players} bind:at={chosen} bind:this={suggest} onpick={pick} />{/if}
    <input
      bind:this={command}
      role="combobox"
      aria-expanded={open}
      aria-controls="suggest"
      aria-autocomplete="list"
      aria-activedescendant={open && chosen >= 0 ? `suggest-${chosen}` : undefined}
      class="mono"
      aria-label={t("console.placeholder")}
      placeholder={t(running ? "console.placeholder" : starting ? "console.starting" : "console.placeholder_off")}
      bind:value={text}
      onkeydown={typing}
      oninput={() => {
        hidden = false;
        if (!text) helping = false;
      }}
      onblur={() => (hidden = true)}
      onfocus={() => (hidden = false)}
      disabled={!running}
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
      maxlength="1000"
    />
    <button disabled={!running}>{t("console.send")}</button>
  </form>{/if}
</section>

<style>
  /* Black in both themes, and so is every control inside it. */
  .console {
    --bg: #000;
    --raised: #262626;
    --line: #3a3a3a;
    --field: #777;
    --ink: #fff;
    --soft: #a3a3a3;
    --on-ink: #000;
    color-scheme: dark;
    position: relative;
    display: flex;
    flex-direction: column;
    /* Leaves room for the header, so the command box stays on screen. */
    height: max(22rem, calc(100dvh - 19rem));
    background: #000;
    color: #e4e4e4;
    border: 1px solid var(--line);
    border-radius: 6px;
    overflow: hidden;
  }
  .out {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scrollbar-gutter: stable;
    padding: 0.9rem 1rem;
    font-size: 0.8125rem;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .out:focus-visible {
    outline: 2px solid #fff;
    outline-offset: -3px;
  }
  .warn {
    color: #f2bb3c;
  }
  .error {
    color: #ff8a82;
    font-weight: inherit;
  }
  .cmd {
    color: #fff;
    font-weight: 700;
  }
  .cmd::before {
    content: "> ";
  }
  .sys {
    margin: 0.35rem 0;
    padding-left: 0.7rem;
    border-left: 4px solid #fff;
    color: #fff;
    font-family: "Figtree Variable", system-ui, sans-serif;
    font-size: 0.9rem;
    font-weight: 650;
  }
  .none {
    color: #a3a3a3;
  }
  mark {
    background: none;
    color: inherit;
    text-decoration: underline;
    text-decoration-thickness: 2px;
    text-underline-offset: 3px;
  }
  .now {
    background: #333;
  }
  .now mark {
    background: #fff;
    color: #000;
    text-decoration: none;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem;
    border-bottom: 1px solid #3a3a3a;
    font-size: 0.875rem;
  }
  .what {
    flex: 1 1 12rem;
  }
  .tool {
    min-height: 44px;
    padding: 0 0.8rem;
    border: 1px solid #777;
    border-radius: 6px;
    background: #000;
    color: #fff;
    font: inherit;
    font-size: 0.875rem;
    font-weight: 650;
    cursor: pointer;
  }
  .tool:hover:not(:disabled) {
    background: var(--raised);
  }
  .tool:active:not(:disabled) {
    background: #fff;
    color: #000;
  }
  .tool:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .bar p {
    display: flex;
    flex: 1 0 100%;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0.25rem 1rem;
    padding: 0 0.25rem;
  }
  .bar a {
    margin-left: auto;
  }
  .find {
    position: absolute;
    top: 0.5rem;
    right: 1.25rem;
  }
  /* The box and its button are one shape: the lit surface and the line run on
     beneath the button, so both end along its slant. */
  form {
    position: relative;
    display: flex;
    gap: 0;
    border-top: 1px solid #3a3a3a;
    background: linear-gradient(#fff, #fff) 0 100% / 0% 3px no-repeat;
    transition:
      background-size var(--smooth) var(--ease),
      background-color var(--quick);
  }
  form:has(input:focus-visible) {
    background-color: #1c1c1c;
    background-size: 100% 3px;
  }
  /* The same sign that stands before a command in the log. */
  form::before {
    content: ">";
    position: absolute;
    top: 50%;
    left: 1rem;
    translate: 0 -50%;
    color: #a3a3a3;
    font-family: ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace;
    font-weight: 700;
    transition: color var(--quick);
    pointer-events: none;
  }
  form:has(input:focus-visible)::before {
    color: #fff;
  }
  form input:not([type="checkbox"], [type="radio"], [type="range"]) {
    flex: 1;
    min-width: 0;
    height: 52px;
    padding: 0 1rem 0 2.2rem;
    border: 0;
    border-radius: 0;
    background: none;
    color: #fff;
    font-family: ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace;
    font-size: 0.9rem;
    text-overflow: ellipsis;
  }
  /* Only seen when the device forces its colours. */
  form input:not([type="checkbox"], [type="radio"], [type="range"]):focus-visible {
    outline-offset: -3px;
  }
  form input::placeholder {
    color: #a3a3a3;
    opacity: 1;
  }
  form button {
    border: 0;
    padding: 0 1.4rem 0 2rem;
    background: #fff;
    color: #000;
    font: inherit;
    font-weight: 700;
    clip-path: polygon(16px 0, 100% 0, 100% 100%, 0 100%);
    cursor: pointer;
  }
  /* A line beneath the word: a straight box would run into the slant. */
  form button:focus-visible {
    outline: 3px solid transparent;
    outline-offset: -6px;
    background: linear-gradient(#000, #000) 2rem calc(100% - 9px) / calc(100% - 3.4rem) 3px no-repeat #fff;
  }
  form button:disabled {
    background: #4a4a4a;
    color: #bbb;
    cursor: not-allowed;
  }
  .latest {
    position: absolute;
    right: 1.25rem;
    bottom: 64px;
    padding: 0.45rem 0.9rem;
    border: 0;
    border-radius: 6px;
    background: #fff;
    color: #000;
    font: inherit;
    font-size: 0.875rem;
    font-weight: 650;
    cursor: pointer;
  }
</style>
