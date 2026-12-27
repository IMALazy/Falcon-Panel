<script lang="ts">
  import { onMount, tick } from "svelte";
  import { api, explain } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { has, t, type Key } from "../lib/i18n.svelte";
  import type { Line } from "../lib/live.svelte";

  let { id, lines, running, starting, canSend }: { id: string; lines: Line[]; running: boolean; starting: boolean; canSend: boolean } = $props();

  let box: HTMLDivElement;
  let follow = $state(true);
  let text = $state("");
  const past: string[] = [];
  let at = 0;

  $effect(() => {
    void lines;
    if (follow) tick().then(() => box?.scrollTo(0, box.scrollHeight));
  });

  // Resizing moves the scroll position too. Only a person scrolling at an
  // unchanged size means "stop following".
  let size = "";
  const measure = () => `${box.clientWidth}x${box.clientHeight}`;
  function onscroll() {
    if (measure() === size) follow = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
  }
  onMount(() => {
    const watch = new ResizeObserver(() => {
      size = measure();
      if (follow) box.scrollTo(0, box.scrollHeight);
    });
    watch.observe(box);
    return () => watch.disconnect();
  });

  function level(l: Line): string {
    if (l.k) return l.k;
    if (/[/ ](ERROR|FATAL|SEVERE)\]|^\s+at |^Caused by|Exception/.test(l.s)) return "error";
    return /[/ ]WARN(ING)?\]/.test(l.s) ? "warn" : "";
  }

  const show = (l: Line) => (l.k === "sys" && has("sys." + l.s) ? t(("sys." + l.s) as Key) : l.s);

  async function send(e: SubmitEvent) {
    e.preventDefault();
    const command = text.trim().replace(/^\//, "");
    if (!command) return;
    try {
      await api("POST", `/servers/${id}/command`, { command });
      if (past.at(-1) !== command) past.push(command);
      at = past.length;
      text = "";
      follow = true;
    } catch (e) {
      notify(explain(e), true);
    }
  }

  function recall(e: KeyboardEvent) {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    at = Math.max(0, Math.min(past.length, at + (e.key === "ArrowUp" ? -1 : 1)));
    text = past[at] ?? "";
  }
</script>

<section class="console" aria-label={t("console.label")}>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="out mono" bind:this={box} {onscroll} role="log" aria-live="off" tabindex="0">
    {#each lines as l (l.n)}
      <div class={level(l)}>{show(l)}</div>
    {:else}
      <div class="none">{t("console.empty")}</div>
    {/each}
  </div>
  {#if !follow}
    <button class="latest" onclick={() => ((follow = true), box.scrollTo(0, box.scrollHeight))}>{t("console.latest")}</button>
  {/if}
  {#if canSend}<form onsubmit={send}>
    <input
      class="mono"
      aria-label={t("console.placeholder")}
      placeholder={t(running ? "console.placeholder" : starting ? "console.starting" : "console.placeholder_off")}
      bind:value={text}
      onkeydown={recall}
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
  .console {
    position: relative;
    display: grid;
    grid-template-rows: 1fr auto;
    /* Leaves room for the header, so the command box stays on screen. */
    height: max(22rem, calc(100dvh - 19rem));
    background: #000;
    color: #e4e4e4;
    border: 1px solid var(--line);
    border-radius: 6px;
    overflow: hidden;
  }
  .out {
    overflow-y: auto;
    padding: 0.9rem 1rem;
    font-size: 0.8125rem;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color-scheme: dark;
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
  form {
    display: flex;
    gap: 0;
    border-top: 1px solid #3a3a3a;
  }
  form input:not([type="checkbox"], [type="radio"], [type="range"]) {
    flex: 1;
    min-width: 0;
    height: 52px;
    border: 0;
    border-radius: 0;
    background: #000;
    color: #fff;
    font-size: 0.9rem;
    padding: 0 1rem;
  }
  form input:focus-visible {
    outline: 2px solid #fff;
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
  form button:focus-visible {
    outline: 3px solid #000;
    outline-offset: -6px;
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
