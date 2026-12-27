<script lang="ts">
  import type { Status } from "../lib/api";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import { menu, toggleMenu, type Item } from "../lib/menu.svelte";
  import Icon from "./Icon.svelte";
  import { power, tone } from "./power";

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
  <button bind:this={button} type="button" class="state" data-tone={tone(status?.state)} aria-haspopup="menu" aria-expanded={!!button && menu.now?.from === button} aria-label={t("power.menu", { name, state: label })} onclick={() => toggleMenu(name, items, button!)}>
    {label}
    <Icon name="down" size={16} />
  </button>
{:else}
  <span class="state" data-tone={tone(status?.state)}>{label}</span>
{/if}

<style>
  .state {
    --tone: #b9b9b6;
    display: inline-flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.7rem;
    min-height: 44px;
    padding: 0 1rem;
    border: 0;
    border-radius: 6px;
    background: var(--tone);
    color: #000;
    font: inherit;
    font-weight: 700;
    white-space: nowrap;
    transition: background 0.3s;
  }
  button.state {
    cursor: pointer;
  }
  button.state:hover {
    background: color-mix(in srgb, var(--tone) 86%, #000);
  }
  .state[data-tone="run"] {
    --tone: var(--run-fill);
  }
  .state[data-tone="busy"] {
    --tone: var(--busy-fill);
  }
  .state[data-tone="bad"] {
    --tone: #ff8a82;
  }
</style>
