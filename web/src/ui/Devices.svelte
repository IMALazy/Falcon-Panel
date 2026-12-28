<script lang="ts">
  import { flip } from "svelte/animate";
  import { api, explain, type Account } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { device } from "../lib/device";
  import { t, when } from "../lib/i18n.svelte";
  import { row, shift } from "../lib/motion";

  let { account, reload }: { account: Account; reload: () => Promise<void> } = $props();

  async function end(path: string) {
    await api("DELETE", "/account/sessions" + path).then(
      () => notify(t("device.ended")),
      (e) => notify(explain(e), true),
    );
    await reload();
  }
  async function endAll() {
    if ((await ask({ title: t("device.all_title"), body: t("device.all_body"), action: t("device.all"), danger: true })) !== null) await end("");
  }
</script>

<section class="stack">
  <div>
    <h2>{t("device.title")}</h2>
    <p class="soft">{t("device.lead")}</p>
  </div>
  <ul class="rows">
    {#each account.sessions as s (s.id)}
      <li transition:row animate:flip={shift}>
        <div>
          <strong>{device(s.agent) || t("device.unknown")}</strong>
          <p class="small soft num">{s.address}{s.address ? ", " : ""}{s.current ? t("device.this") : t("device.seen", { time: when(s.seen_at || s.created_at) })}</p>
        </div>
        {#if !s.current}<button class="button small-button" type="button" onclick={() => end("/" + s.id)}>{t("app.logout")}</button>{/if}
      </li>
    {/each}
  </ul>
  {#if account.sessions.length > 1}<button class="button" type="button" onclick={endAll}>{t("device.all")}</button>{/if}
</section>

<style>
  section > .button {
    justify-self: start;
  }
</style>
