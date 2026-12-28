<script lang="ts">
  import { onMount, tick } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { has, t, type Key } from "../lib/i18n.svelte";
  import type { Line } from "../lib/live.svelte";
  import Copy from "./Copy.svelte";
  import Search from "./Search.svelte";
  import Select from "./Select.svelte";
  import ShareLog from "./ShareLog.svelte";
  import Suggest from "./Suggest.svelte";
  import { online } from "../lib/commands";
  import { bits, entries, found, level, linesOf, parts, passes, pieces, step, type Level } from "../lib/logs";
  import { openMenu } from "../lib/menu.svelte";
  import { playerItems } from "../lib/players";
  import { remember } from "../lib/recall";

  // full is the address of the whole log file, if the person may read files.
  let { id, lines, running, starting, canSend, bedrock, full }: { id: string; lines: Line[]; running: boolean; starting: boolean; canSend: boolean; bedrock: boolean; full: string } = $props();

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
  let sharing = $state(false);
  let opener = $state.raw<HTMLButtonElement>();

  const all = $derived(entries(lines));
  const shown = $derived(only === "all" ? all : all.filter((e) => linesOf(e).some((l) => passes(l, only))));
  const sought = $derived(finding ? query : "");
  const hits = $derived(sought ? shown.filter((e) => linesOf(e).some((l) => found(show(l), sought))).map((e) => e.n) : []);
  const position = $derived(current === null ? 0 : hits.indexOf(current) + 1);

  // Stack traces are folded until asked for, or until the search is in them.
  let opened = $state<number[]>([]);
  function unfold(n: number) {
    follow = false; // whoever opens one wants to read it
    opened = opened.includes(n) ? opened.filter((x) => x !== n) : [...opened, n];
  }

  // What the pointer or a finger is on can be copied. One button moves along
  // instead of every line having its own.
  let over = $state<number | null>(null);
  function touch(e: PointerEvent) {
    const n = (e.target as Element).closest<HTMLElement>("[data-n]")?.dataset.n;
    if (n !== undefined) over = Number(n);
  }

  async function choose(n: number | null) {
    current = n;
    if (n === null) return;
    follow = false;
    await tick();
    const el = box.querySelector(`[data-n="${n}"]`);
    const spot = (el?.querySelector("mark") ?? el)?.getBoundingClientRect();
    if (spot) box.scrollBy(0, spot.top - box.getBoundingClientRect().top - (box.clientHeight - spot.height) / 2);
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

<!-- .say keeps every space it is given, so what is in it stays on one line. -->
{#snippet said(text: string)}
  {#each bits(text) as b, i (i)}{const items = $derived(b.player && canSend && running ? playerItems(id, b.player, bedrock) : [])}{#if b.href}<a href={b.href} target="_blank" rel="noreferrer">{b.text}</a>{:else if items.length}<!-- The list of players beside the console has the same menu for the keyboard. --><button type="button" class="player" tabindex="-1" aria-haspopup="menu" onclick={(e) => openMenu(b.text, items, e.currentTarget)}>{b.text}</button>{:else}{b.text}{/if}{/each}
{/snippet}
{#snippet words(l: Line)}
  {const s = $derived(show(l))}
  {const p = $derived(sought || l.k ? null : parts(s))}
  <span class="say">{#if sought}{#each pieces(s, sought) as w, i (i)}{#if i % 2}<mark>{w}</mark>{:else}{w}{/if}{/each}{:else if p}<span class="head">{p.time}{#if p.tag}{" ["}<span class="thread">{p.thread}</span>{p.tag}{/if}</span>{" "}{@render said(p.text)}{:else}{@render said(s)}{/if}</span>
{/snippet}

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
          { value: "chat", label: t("console.only_chat") },
          { value: "players", label: t("console.only_players") },
          { value: "commands", label: t("console.only_commands") },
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
    <!-- A row of its own, so that no button lies on top of the log. -->
    <div class="strip">
      {#if full}<a href={full}>{t("console.full")}</a>{/if}
      <button class="tool" aria-haspopup="dialog" onclick={() => (sharing = true)}>{t("share.open")}</button>
      <button class="tool" bind:this={opener} onclick={find}>{t("console.find")}</button>
    </div>
  {/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="out mono" bind:this={box} {onscroll} onpointerover={touch} onpointerleave={() => (over = null)} role="log" aria-live="off" tabindex="0">
    {#each shown as e (e.n)}
      {const hit = $derived(!!sought && e.rest.some((l) => found(l.s, sought)))}
      {const open = $derived(hit || opened.includes(e.n))}
      <div class={{ now: position && e.n === current }} data-n={e.n}>
        <div class={level(e.line)}>{@render words(e.line)}{#if e.times > 1}<span class="times"><span aria-hidden="true">×{e.times}</span><span class="unseen">{t("console.times", { n: e.times })}</span></span>{/if}</div>
        {#each e.more as l (l.n)}<div class={level(l)}>{@render words(l)}</div>{/each}
        {#if over === e.n}<span class="grab">{#key e.n}<Copy picture text={linesOf(e).map(show).join("\n")} />{/key}</span>{/if}
        {#if e.rest.length}
          {#if open}
            {#each e.rest as l (l.n)}<div class={/^\s*Caused by/.test(l.s) ? "error" : "trace"}>{@render words(l)}</div>{/each}
          {:else if e.cause}<div class="error">{@render words(e.cause)}</div>{/if}
          {#if !hit}<button class="fold" aria-expanded={open} onclick={() => unfold(e.n)}>{open ? t("console.fold") : t("console.unfold", { n: e.rest.length })}</button>{/if}
        {/if}
      </div>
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
<!-- Outside, as the console has colours of its own. -->
{#if sharing}<ShareLog {id} file={!!full} seen={lines.map(show).join("\n")} onclose={() => (sharing = false)} />{/if}

<style>
  /* Dark in both themes, and so is every control inside it. */
  .console {
    --bg: var(--log);
    --raised: #2a2a29;
    --line: #3a3a38;
    --field: #868683;
    --ink: #efefec;
    --soft: #a5a5a1;
    --on-ink: var(--log);
    color-scheme: dark;
    position: relative;
    display: flex;
    flex-direction: column;
    /* Leaves room for the header, so the command box stays on screen. */
    height: max(22rem, calc(100dvh - 19rem));
    background: var(--bg);
    color: #d2d2ce;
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
    overflow-wrap: anywhere;
  }
  .say {
    white-space: pre-wrap;
  }
  .player {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 700;
    cursor: pointer;
  }
  .player:hover,
  .player:active {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  [data-n] {
    position: relative;
  }
  .grab {
    position: absolute;
    top: -2px;
    right: 0.75rem;
    background: var(--raised);
    border-radius: 6px;
  }
  .grab :global(.icon) {
    width: 28px;
    height: 26px;
  }
  @media (pointer: coarse) {
    .grab {
      top: -12px;
    }
    .grab :global(.icon) {
      width: 44px;
      height: 44px;
    }
  }
  /* An empty line of the server stays a line. */
  .out [data-n] > div {
    min-height: 1lh;
  }
  /* On a narrow screen the thread would take half of every line. */
  @media (max-width: 600px) {
    .thread {
      display: none;
    }
  }
  .out:focus-visible {
    outline: 2px solid var(--ink);
    outline-offset: -3px;
  }
  .warn {
    color: #f2bb3c;
  }
  .error {
    color: #ff8a82;
    font-weight: inherit;
  }
  /* When and from where, a step behind what was said. */
  .head,
  .trace {
    color: var(--soft);
  }
  .times {
    display: inline-block;
    margin-left: 0.6rem;
    padding: 0 0.75rem;
    background: #333;
    color: var(--ink);
    font-weight: 700;
    clip-path: polygon(0.4rem 0, 100% 0, calc(100% - 0.4rem) 100%, 0 100%);
  }
  .fold {
    padding: 0.15rem 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-weight: 700;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
  @media (pointer: coarse) {
    .fold {
      min-height: 44px;
    }
  }
  .cmd {
    color: var(--ink);
    font-weight: 700;
  }
  .cmd::before {
    content: "> ";
  }
  .sys {
    margin: 0.35rem 0;
    padding-left: 0.7rem;
    border-left: 4px solid var(--ink);
    color: var(--ink);
    font-family: "Figtree Variable", system-ui, sans-serif;
    font-size: 0.9rem;
    font-weight: 650;
  }
  .none {
    color: var(--soft);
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
    background: var(--ink);
    color: var(--on-ink);
    text-decoration: none;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem;
    border-bottom: 1px solid var(--line);
    font-size: 0.875rem;
  }
  .what {
    flex: 1 1 12rem;
  }
  .tool {
    min-height: 44px;
    padding: 0 0.8rem;
    border: 1px solid var(--field);
    border-radius: 6px;
    background: var(--bg);
    color: var(--ink);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 650;
    cursor: pointer;
  }
  .tool:hover:not(:disabled) {
    background: var(--raised);
  }
  .tool:active:not(:disabled) {
    background: var(--ink);
    color: var(--on-ink);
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
  .strip {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem;
    padding: 0.4rem 0.5rem 0.4rem 1rem;
    border-bottom: 1px solid var(--line);
    font-size: 0.875rem;
  }
  .strip a {
    margin-right: auto;
    color: var(--ink);
  }
  @media (pointer: fine) and (min-width: 821px) {
    .strip .tool {
      min-height: 34px;
    }
  }
  /* The box and its button are one shape: the lit surface and the line run on
     beneath the button, so both end along its slant. */
  form {
    position: relative;
    display: flex;
    gap: 0;
    border-top: 1px solid var(--line);
    background: linear-gradient(var(--ink), var(--ink)) 0 100% / 0% 3px no-repeat;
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
    color: var(--soft);
    font-family: ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace;
    font-weight: 700;
    transition: color var(--quick);
    pointer-events: none;
  }
  form:has(input:focus-visible)::before {
    color: var(--ink);
  }
  form input:not([type="checkbox"], [type="radio"], [type="range"]) {
    flex: 1;
    min-width: 0;
    height: 52px;
    padding: 0 1rem 0 2.2rem;
    border: 0;
    border-radius: 0;
    background: none;
    color: var(--ink);
    font-family: ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace;
    font-size: 0.9rem;
    text-overflow: ellipsis;
  }
  /* Only seen when the device forces its colours. */
  form input:not([type="checkbox"], [type="radio"], [type="range"]):focus-visible {
    outline-offset: -3px;
  }
  form input::placeholder {
    color: var(--soft);
    opacity: 1;
  }
  form button {
    border: 0;
    padding: 0 1.4rem 0 2rem;
    background: var(--ink);
    color: var(--on-ink);
    font: inherit;
    font-weight: 700;
    clip-path: polygon(16px 0, 100% 0, 100% 100%, 0 100%);
    cursor: pointer;
  }
  /* A line beneath the word: a straight box would run into the slant. */
  form button:focus-visible {
    outline: 3px solid transparent;
    outline-offset: -6px;
    background: linear-gradient(var(--on-ink), var(--on-ink)) 2rem calc(100% - 9px) / calc(100% - 3.4rem) 3px no-repeat var(--ink);
  }
  form button:disabled {
    background: #4a4a4a;
    color: #bbb;
    cursor: not-allowed;
  }
  .latest {
    position: absolute;
    left: 50%;
    bottom: 64px;
    translate: -50%;
    padding: 0.45rem 0.9rem;
    border: 0;
    border-radius: 6px;
    background: var(--ink);
    color: var(--on-ink);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 650;
    cursor: pointer;
  }
</style>
