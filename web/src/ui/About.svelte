<script lang="ts">
  import { api, explain, type Update } from "../lib/api";
  import { session, SUPPORT } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import Copy from "./Copy.svelte";
  import Icon from "./Icon.svelte";

  // Which Falcon this is, and whether there is a newer one. It only looks when
  // asked, as that tells the download site about this panel.
  let found = $state.raw<Update | null>(null);
  let error = $state("");
  let busy = $state(false);

  async function look() {
    busy = true;
    error = "";
    try {
      found = await api<Update>("GET", "/update");
    } catch (e) {
      found = null;
      error = explain(e);
    }
    busy = false;
  }
</script>

<section>
  <h2>Falcon <span class="num">{session.version}</span></h2>
  <div class="row">
    {#if session.user?.admin}<button class="button small-button" type="button" disabled={busy} onclick={look}>{t(busy ? "about.checking" : "about.check")}</button>{/if}
    <a class="button small-button" href={SUPPORT} target="_blank" rel="noreferrer"><Icon name="heart" size={16} />{t("app.support")}</a>
  </div>
  <div role="status">
    {#if found?.newer}
      <div class="note">
        <p>
          <strong>{t("about.newer", { v: found.latest })}</strong>
          {#if found.page}<a href={found.page} target="_blank" rel="noreferrer">{t("about.news")}</a>{/if}
        </p>
        {#if found.command}
          <p>{t("about.how")}</p>
          <p class="command"><code>{found.command}</code><Copy text={found.command} picture /></p>
        {/if}
      </div>
    {:else if found}
      <p>{t("about.newest")}</p>
    {/if}
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  section {
    display: grid;
    gap: 0.9rem;
  }
  [role="status"]:empty {
    display: none;
  }
  .button {
    gap: 0.5rem;
  }
  .note {
    display: grid;
    gap: 0.5rem;
  }
  .command {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-left: 0.85rem;
    background: var(--bg);
  }
</style>
