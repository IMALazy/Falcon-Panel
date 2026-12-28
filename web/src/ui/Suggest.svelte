<script lang="ts">
  import { untrack } from "svelte";
  import { api } from "../lib/api";
  import { known, next, type Command } from "../lib/commands";
  import { t } from "../lib/i18n.svelte";
  import { pop } from "../lib/motion";
  import { recall } from "../lib/recall";

  // What can be typed next in the command box, as the running server tells it.
  // text is what stands in the box, and at the option chosen with the arrows.
  let { id, text, players, at = $bindable(-1), onpick }: { id: string; text: string; players: string[]; at?: number; onpick: (text: string) => void } = $props();

  interface Row {
    word: string; // empty for something the person has to think of
    more: string;
    about: string;
  }

  let answers = $state.raw<Record<string, Command[]>>({});
  let failed = $state(false);
  let list = $state<HTMLElement>();

  const line = $derived(text.replace(/^\s*\/?/, ""));
  const cut = $derived(line.lastIndexOf(" ") + 1);
  const part = $derived(line.slice(cut).toLowerCase());
  const root = $derived(answers[""]);
  const name = (c: Command) => c.text.split(" ")[0];

  // "tp" is only another name of "teleport", which knows how to go on.
  const before = $derived.by(() => {
    const typed = line.slice(0, cut).trim().replace(/\s+/g, " ");
    const [head] = typed.split(" ");
    const alias = root && head ? next(root, head).alias : "";
    return alias ? alias + typed.slice(head.length) : typed;
  });
  const real = $derived(!before || !!root?.some((c) => name(c) === before.split(" ")[0]));

  async function load(of: string) {
    if (untrack(() => answers[of])) return;
    try {
      const got = await api<Command[]>("GET", `/servers/${id}/commands?${new URLSearchParams({ of })}`);
      answers = { ...answers, [of]: got };
      failed = false;
    } catch {
      failed = true;
    }
  }
  $effect(() => void load(""));
  $effect(() => {
    const of = before;
    if (!of || !real) return;
    const timer = setTimeout(() => load(of), 200);
    return () => clearTimeout(timer);
  });

  const rows = $derived.by((): Row[] => {
    const fits = (all: Row[]) => [...all.filter((r) => r.word.toLowerCase().startsWith(part)), ...all.filter((r) => part && r.word.toLowerCase().indexOf(part) > 0)];
    if (!before) {
      const used = recall(id);
      return fits((root ?? []).map((c) => ({ word: name(c), more: c.text.slice(name(c).length).trim(), about: c.about ?? "" })).sort((a, b) => (used[b.word] ?? 0) - (used[a.word] ?? 0)));
    }
    const n = next(answers[before] ?? [], before);
    const plain = (word: string) => ({ word, more: "", about: "" });
    const values = n.hints.flatMap((h) => known(h, players).map((w) => ({ ...plain(w), more: h })));
    return [...fits([...n.words.map(plain), ...values]), ...n.hints.map((h) => ({ word: "", more: h, about: "" }))];
  });
  const choices = $derived(rows.filter((r) => r.word).slice(0, 100));
  const hints = $derived(rows.filter((r) => !r.word));
  const waiting = $derived(!failed && (!root || (real && !answers[before])));

  $effect(() => {
    void choices;
    at = -1;
  });
  $effect(() => {
    if (at >= 0) list?.querySelector(`#suggest-${at}`)?.scrollIntoView({ block: "nearest" });
  });

  const full = (word: string) => text.slice(0, text.length - (line.length - cut)) + word + " ";

  export const count = () => choices.length;
  // take finishes the word being typed, and says whether there was one.
  export function take(n = Math.max(0, at)): boolean {
    const r = choices[n];
    if (!r) return false;
    onpick(full(r.word));
    return true;
  }
</script>

<div class="box" transition:pop>
  {#if hints.length}<p class="hint">{t("console.fill")} {#each hints as h (h.more)}<code>{h.more}</code> {/each}</p>{/if}
  {#if choices.length}
    <div class="list" id="suggest" role="listbox" aria-label={t("console.commands")} bind:this={list}>
      {#each choices as r, i (r.word + "/" + r.more)}
        <!-- The keys are handled by the command box, which keeps the focus. -->
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div id="suggest-{i}" class={["mono", { at: i === at }]} role="option" tabindex="-1" aria-selected={i === at} onpointerdown={(e) => e.preventDefault()} onclick={() => take(i)}>
          <strong>{r.word}</strong><span class="more">{r.more}</span>{#if r.about}<span class="about">{r.about}</span>{/if}
        </div>
      {/each}
    </div>
  {:else if waiting}
    <p>{t("console.asking")}</p>
  {:else if failed || !root?.length}
    <p>{t("console.no_commands")}</p>
  {:else if !hints.length}
    <p>{t(before && real && !part ? "console.complete" : "console.no_command")}</p>
  {/if}
  <p class="keys">{t("console.keys")}</p>
</div>

<style>
  .box {
    position: absolute;
    right: 0;
    bottom: 100%;
    left: 0;
    z-index: 2;
    display: flex;
    flex-direction: column;
    max-height: min(19rem, 45dvh);
    border-top: 1px solid var(--field);
    background: #111;
    font-size: 0.875rem;
  }
  .list {
    min-height: 0;
    overflow-y: auto;
  }
  .list > div {
    display: flex;
    align-items: baseline;
    gap: 0.8rem;
    padding: 0.45rem 1rem;
    white-space: nowrap;
    cursor: pointer;
  }
  .list > div:hover {
    background: var(--raised);
  }
  .list > div:active,
  .list > .at {
    background: var(--ink);
    color: var(--on-ink);
  }
  .list > div:active span,
  .at span {
    color: inherit;
  }
  strong {
    flex: none;
    color: inherit;
  }
  span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--soft);
  }
  .about {
    flex: 0 1 auto;
    margin-left: auto;
    font-family: "Figtree Variable", system-ui, sans-serif;
  }
  p {
    flex: none;
    padding: 0.5rem 1rem;
    color: var(--soft);
  }
  code {
    margin-right: 0.4rem;
    color: var(--ink);
  }
  .keys {
    border-top: 1px solid var(--line);
    font-size: 0.8rem;
  }
  @media (pointer: coarse), (max-width: 820px) {
    .list > div {
      align-items: center;
      min-height: 44px;
    }
    .keys {
      display: none;
    }
  }
</style>
