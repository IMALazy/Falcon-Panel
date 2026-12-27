<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { api, explain, kindName, type Server } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import { row, shift } from "../lib/motion";
  import Empty from "../ui/Empty.svelte";
  import Field from "../ui/Field.svelte";
  import Icon from "../ui/Icon.svelte";
  import Loading from "../ui/Loading.svelte";
  import Select from "../ui/Select.svelte";
  import Submit from "../ui/Submit.svelte";

  // Which servers players reach through this proxy.
  let { server }: { server: Server } = $props();

  interface Behind {
    id: string;
    name: string; // for the proxy
    server: string;
    kind: string;
    prepared: boolean;
  }
  let list = $state<Behind[] | null>(null);
  let others = $state<Behind[]>([]);
  let saved = $state("");
  let error = $state("");
  let busy = $state(false);

  const shape = (l: Behind[]) => JSON.stringify(l.map((b) => [b.id, b.name]));
  const changed = $derived(!!list && shape(list) !== saved);

  function take(v: { servers: Behind[]; others: Behind[] }) {
    list = v.servers;
    others = v.others;
    saved = shape(v.servers);
  }
  onMount(async () => {
    try {
      take(await api("GET", `/servers/${server.id}/proxy`));
    } catch (e) {
      error = explain(e);
    }
  });

  function add(id: string) {
    const b = others.find((o) => o.id === id);
    if (!b || !list) return;
    const plain = b.server.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 28) || "server";
    let name = plain;
    for (let n = 2; list.some((x) => x.name === name); n++) name = `${plain}-${n}`;
    list.push({ ...b, name });
    others = others.filter((o) => o !== b);
  }
  function drop(b: Behind) {
    list = list!.filter((x) => x.id !== b.id);
    others.push({ ...b, name: "" });
  }
  function up(at: number) {
    const [b] = list!.splice(at, 1);
    list!.splice(at - 1, 0, b);
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      take(await api("PUT", `/servers/${server.id}/proxy`, { servers: list!.map(({ id, name }) => ({ id, name })) }));
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<div class="stack">
  <p class="lead">{t("proxy.lead")}</p>
  {#if list}
    <form onsubmit={save}>
      {#if list.length}
        <ol class="rows">
          {#each list as b, n (b.id)}
            <li transition:row animate:flip={shift}>
              <div>
                <strong>{b.server}</strong>
                <p class="small soft">{kindName(b.kind)}{#if n === 0}, {t("proxy.first")}{/if}</p>
                {#if !b.prepared}<p class="small">{t("proxy.by_hand", { kind: kindName(b.kind) })}</p>{/if}
              </div>
              <div class="row">
                <div class="name">
                  <Field id="proxy-{b.id}" label={t("proxy.name")}>
                    <input id="proxy-{b.id}" bind:value={b.name} required maxlength="32" pattern="[a-z0-9_\-]+" autocomplete="off" autocapitalize="none" spellcheck="false" />
                  </Field>
                </div>
                <button class="icon framed" type="button" disabled={n === 0} aria-label={t("proxy.up", { name: b.server })} onclick={() => up(n)}><Icon name="up" /></button>
                <button class="icon framed" type="button" aria-label={t("proxy.remove", { name: b.server })} onclick={() => drop(b)}><Icon name="close" /></button>
              </div>
            </li>
          {/each}
        </ol>
      {:else}
        <Empty title={t("proxy.empty")} about={t(others.length ? "proxy.empty_about" : "proxy.none")} />
      {/if}
      {#if others.length}
        <div class="narrow">
          <Field id="proxy-add" label={t("proxy.add")}>
            <Select id="proxy-add" bind:value={() => "", add} placeholder={t("proxy.pick")} options={others.map((o) => ({ value: o.id, label: `${o.server} (${kindName(o.kind)})` }))} />
          </Field>
        </div>
      {/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      {#if list.length || changed}
        <p class="small soft">{t("proxy.safe")}</p>
        <Submit {busy} failed={!!error} told={t("app.saved")} disabled={!changed}>{t("app.save")}</Submit>
      {/if}
    </form>
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {:else}
    <Loading />
  {/if}
</div>

<style>
  .lead {
    max-width: 42rem;
  }
  .name {
    width: 12rem;
  }
  li .row {
    align-items: end;
  }
  @media (max-width: 640px) {
    li .row {
      width: 100%;
    }
    .name {
      flex: 1;
      width: auto;
    }
  }
</style>
