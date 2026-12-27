<script lang="ts">
  import type { Status } from "../lib/api";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import { menu, toggleMenu, type Item } from "../lib/menu.svelte";
  import Icon from "./Icon.svelte";
  import { power, tone } from "./power";
  import Tone from "./Tone.svelte";

  // Says what state the server is in, and opens what can be done about it.
  let { id, name, status, allowed, onchange }: { id: string; name: string; status: Status | null | undefined; allowed: boolean; onchange?: () => void } = $props();

  let button = $state.raw<HTMLElement>();
  const label = $derived(t(status ? `state.${status.state}` : "state.unreachable"));
  const act = (action: "start" | "stop" | "restart" | "kill") => async () => {
    await power(id, action);
    onchange?.();
  };

  async function kill() {
    if ((await ask({ title: t("power.kill_title", { name }), body: t("power.kill_body"), action: t("power.kill"), danger: true })) !== null) await act("kill")();
  }

  const start: Item = $derived({ label: t("power.start"), run: act("start") });
  const restart: Item = $derived({ label: t("power.restart"), run: act("restart") });
  const stop: Item = $derived({ label: t("power.stop"), run: act("stop") });
  const force: Item = $derived({ label: t("power.kill"), run: kill, danger: true });
  const items = $derived.by<Item[]>(() => {
    switch (allowed ? status?.state : undefined) {
      case "offline":
      case "crashed":
        return [start];
      case "asleep":
        return [{ ...start, label: t("power.wake") }, { ...stop, label: t("power.turn_off") }];
      case "starting":
        return [stop, force];
      case "running":
        return [restart, stop, force];
      case "stopping":
        return [force];
    }
    return [];
  });
</script>

{#if items.length}
  <button bind:this={button} type="button" class="state" aria-haspopup="menu" aria-expanded={!!button && menu.now?.from === button} aria-label={t("power.menu", { name, state: label })} onclick={() => toggleMenu(name, items, button!)}>
    <Tone tone={tone(status?.state)} />
    <span>{label}</span>
    <Icon name="down" size={16} />
  </button>
{:else}
  <span class="state"><Tone tone={tone(status?.state)} /><span>{label}</span></span>
{/if}

<style>
  .state {
    /* Black words need a lighter red, and a lighter grey in the dark. */
    --bad-fill: #ff8a82;
    --off-fill: #b9b9b6;
    position: relative;
    isolation: isolate;
    overflow: hidden;
    display: inline-flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.7rem;
    min-height: 44px;
    padding: 0 1rem;
    border: 0;
    border-radius: 6px;
    background: none;
    color: #000;
    font: inherit;
    font-weight: 700;
    white-space: nowrap;
  }
  button.state {
    cursor: pointer;
    transition: transform var(--quick);
  }
  button.state:active {
    transform: translateY(2px);
  }
  .state > :global(:not(.tone)) {
    position: relative;
  }
  /* Darkens the colour, whatever it is. */
  button.state::before {
    content: "";
    position: absolute;
    inset: 0;
    z-index: 1;
    background: #000;
    opacity: 0;
    transition: opacity var(--quick);
  }
  button.state:hover::before {
    opacity: 0.14;
  }
  .state > :global(svg) {
    transition: transform var(--smooth) var(--ease);
  }
  .state[aria-expanded="true"] > :global(svg) {
    transform: scaleY(-1);
  }
</style>
