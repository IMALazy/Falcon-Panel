<script lang="ts">
  import { flip } from "svelte/animate";
  import { api, explain, type Server } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { row, shift } from "../lib/motion";
  import Field from "./Field.svelte";
  import Submit from "./Submit.svelte";

  // What backups leave out. Every change is saved at once.
  let { server, onchange }: { server: Server; onchange: (s: Server) => void } = $props();
  let text = $state("");
  let error = $state("");
  let busy = $state(false);

  async function save(list: string[]) {
    busy = true;
    error = "";
    try {
      onchange(await api<Server>("PATCH", `/servers/${server.id}`, { backup_skip: list }));
      text = "";
      notify(t("app.saved"));
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<div class="stack narrow">
  <p class="soft">{t("skip.lead")}</p>
  {#if server.backup_skip.length}
    <ul class="rows">
      {#each server.backup_skip as s (s)}
        <li transition:row animate:flip={shift}>
          <span class="mono">{s}</span>
          <button class="button small-button" type="button" onclick={() => save(server.backup_skip.filter((x) => x !== s))}>{t("skip.back")}</button>
        </li>
      {/each}
    </ul>
  {/if}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      save([...server.backup_skip.filter((x) => x !== text.trim()), text.trim()]);
    }}
  >
    <Field id="skip" label={t("skip.path")} hint={t("skip.hint")} refused={!!error}>
      <input id="skip" bind:value={text} required maxlength="300" placeholder="plugins/dynmap/web" autocomplete="off" autocapitalize="none" spellcheck="false" />
    </Field>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <Submit class="" {busy}>{t("skip.add")}</Submit>
  </form>
</div>
